package bybit

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"sync"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// B1 stream contracts (02/06 B1, E7): a book with a sequence break is
// invalid until a fresh snapshot resyncs it; trades replayed after a
// reconnect deduplicate by execId. WHY wire parsing here: this layer
// validates and reduces (sequence state, zero-size removals) at the
// wire level. The root WS model now carries u/seq/cts too (task 09);
// this local struct stays the single validated entry point.

var (
	ErrBookResyncRequired = errors.New("order book resync required")
	ErrBookSequenceGap    = errors.New("order book sequence gap")
)

type BookState int

const (
	BookUnsynced BookState = iota
	BookSynced
	BookResyncRequired
)

func (s BookState) String() string {
	switch s {
	case BookSynced:
		return "synced"
	case BookResyncRequired:
		return "resync-required"
	default:
		return "unsynced"
	}
}

// OrderBookFeed reduces snapshot/delta messages into one book.
// WHY strict u+1: Bybit guarantees sequential update ids per stream;
// any jump means missed deltas, and a book built on missed deltas must
// never be presented as current (E7: "Buch nach Sequenzbruch ungültig").
type OrderBookFeed struct {
	// WHY mu: the live loop, reconnect replay and Snapshot readers share
	// one feed; unsynchronized map/state access races (task 03). The
	// lock is never held across network operations — wire parsing in
	// ApplyWireMessage happens before ApplySnapshot/ApplyDelta lock.
	mu       sync.Mutex
	seriesID string
	state    BookState
	updateID int64
	seq      int64
	bids     map[string]string
	asks     map[string]string
	lastTime time.Time
}

func NewOrderBookFeed(seriesID string) *OrderBookFeed {
	return &OrderBookFeed{seriesID: seriesID, bids: map[string]string{}, asks: map[string]string{}}
}

func (f *OrderBookFeed) State() BookState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func applyLevels(dst map[string]string, levels []domain.BookLevel) {
	for _, lv := range levels {
		if lv.Size == "0" {
			delete(dst, lv.Price) // delta zero size removes the level
			continue
		}
		dst[lv.Price] = lv.Size
	}
}

// ApplySnapshot replaces the book and resyncs the feed (also the only
// way out of BookResyncRequired — replay after a break, 06 B1).
func (f *OrderBookFeed) ApplySnapshot(book domain.OrderBook) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if book.SeriesID != f.seriesID {
		return fmt.Errorf("snapshot series %q != feed series %q", book.SeriesID, f.seriesID)
	}
	if err := book.Validate(); err != nil {
		return err
	}
	f.bids, f.asks = map[string]string{}, map[string]string{}
	applyLevels(f.bids, book.Bids)
	applyLevels(f.asks, book.Asks)
	f.updateID, f.seq, f.lastTime = book.UpdateID, book.Seq, book.Time
	f.state = BookSynced
	return nil
}

// ApplyDelta applies one sequenced delta. Duplicates (u <= applied) are
// idempotent no-ops (replay overlap); a gap flips the feed to
// resync-required and refuses the delta.
func (f *OrderBookFeed) ApplyDelta(book domain.OrderBook) (applied bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state != BookSynced {
		return false, fmt.Errorf("%w: state %s", ErrBookResyncRequired, f.state)
	}
	if book.SeriesID != f.seriesID {
		return false, fmt.Errorf("delta series %q != feed series %q", book.SeriesID, f.seriesID)
	}
	if err := book.Validate(); err != nil {
		return false, err
	}
	if book.UpdateID <= f.updateID {
		return false, nil // replay duplicate: already reflected
	}
	if book.UpdateID != f.updateID+1 {
		f.state = BookResyncRequired
		return false, fmt.Errorf("%w: expected u=%d got u=%d", ErrBookSequenceGap, f.updateID+1, book.UpdateID)
	}
	applyLevels(f.bids, book.Bids)
	applyLevels(f.asks, book.Asks)
	f.updateID = book.UpdateID
	if book.Seq != 0 {
		f.seq = book.Seq
	}
	f.lastTime = book.Time
	return true, nil
}

func lessRat(a, b string) bool {
	ra, okA := new(big.Rat).SetString(a)
	rb, okB := new(big.Rat).SetString(b)
	if !okA || !okB {
		return a < b
	}
	return ra.Cmp(rb) < 0
}

func sortedLevels(m map[string]string, descending bool) []domain.BookLevel {
	out := make([]domain.BookLevel, 0, len(m))
	for p, s := range m {
		out = append(out, domain.BookLevel{Price: p, Size: s})
	}
	sort.Slice(out, func(i, j int) bool {
		if descending {
			return lessRat(out[j].Price, out[i].Price)
		}
		return lessRat(out[i].Price, out[j].Price)
	})
	return out
}

// Snapshot returns the reduced book (bids desc, asks asc — wire order).
func (f *OrderBookFeed) Snapshot() domain.OrderBook {
	f.mu.Lock()
	defer f.mu.Unlock()
	return domain.OrderBook{SeriesID: f.seriesID, Time: f.lastTime, UpdateID: f.updateID,
		Seq: f.seq, Bids: sortedLevels(f.bids, true), Asks: sortedLevels(f.asks, false)}
}

// wsWire is the documented public orderbook/trade message shape.
// WHY own struct: keeps u/seq/cts that the generated model drops.
type wsWire struct {
	Topic string          `json:"topic"`
	Type  string          `json:"type"` // snapshot|delta (orderbook); absent for trade
	Ts    int64           `json:"ts"`
	Cs    int64           `json:"cs"`
	Data  json.RawMessage `json:"data"`
}

type wsBookData struct {
	Symbol string     `json:"s"`
	Bids   [][]string `json:"b"`
	Asks   [][]string `json:"a"`
	U      int64      `json:"u"`
	Seq    int64      `json:"seq"`
	Cts    int64      `json:"cts"`
}

// ApplyWireMessage routes one raw WS message into the feed. Trade
// messages are handled by TradeFeed.ApplyWireMessage instead.
func (f *OrderBookFeed) ApplyWireMessage(raw []byte) (applied bool, err error) {
	var w wsWire
	if err := json.Unmarshal(raw, &w); err != nil {
		return false, fmt.Errorf("wire decode: %w", err)
	}
	var d wsBookData
	if err := json.Unmarshal(w.Data, &d); err != nil {
		return false, fmt.Errorf("book data decode: %w", err)
	}
	conv := func(rows [][]string) ([]domain.BookLevel, error) {
		out := make([]domain.BookLevel, 0, len(rows))
		for i, row := range rows {
			if len(row) < 2 {
				return nil, fmt.Errorf("book level %d has %d fields", i, len(row))
			}
			p, cerr := canon(row[0])
			if cerr != nil {
				return nil, cerr
			}
			s, cerr := canon(row[1])
			if cerr != nil {
				return nil, cerr
			}
			out = append(out, domain.BookLevel{Price: p, Size: s})
		}
		return out, nil
	}
	bids, err := conv(d.Bids)
	if err != nil {
		return false, err
	}
	asks, err := conv(d.Asks)
	if err != nil {
		return false, err
	}
	seq := d.Seq
	if seq == 0 {
		seq = w.Cs // WHY fallback: cs is the cross sequence on the envelope
	}
	book := domain.OrderBook{SeriesID: f.seriesID, Time: time.UnixMilli(w.Ts).UTC(),
		UpdateID: d.U, Seq: seq, Bids: bids, Asks: asks}
	if d.Cts != 0 {
		book.Cts = time.UnixMilli(d.Cts).UTC()
	}
	switch w.Type {
	case "snapshot":
		return true, f.ApplySnapshot(book)
	case "delta", "":
		return f.ApplyDelta(book)
	default:
		return false, fmt.Errorf("unknown orderbook message type %q", w.Type)
	}
}
