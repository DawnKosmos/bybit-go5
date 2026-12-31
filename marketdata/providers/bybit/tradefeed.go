package bybit

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// TradeFeed deduplicates trades by execId across reconnect replays.
// WHY conflict is an error: same execId with different content is a
// revision the snapshot layer must decide, never a silent overwrite.
type TradeFeed struct {
	// WHY mu: reconnect replay and Trades() readers share this map;
	// unsynchronized access races (task 03). Lock held only for the
	// in-memory dedupe check/insert, never across network reads.
	mu       sync.Mutex
	seriesID string
	byExec   map[string]domain.Trade
}

func NewTradeFeed(seriesID string) *TradeFeed {
	return &TradeFeed{seriesID: seriesID, byExec: map[string]domain.Trade{}}
}

func (f *TradeFeed) Apply(t domain.Trade) (isNew bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t.SeriesID != f.seriesID {
		return false, fmt.Errorf("trade series %q != feed series %q", t.SeriesID, f.seriesID)
	}
	if err := t.Validate(); err != nil {
		return false, fmt.Errorf("trade %s side=%q price=%q size=%q: %w", t.ExecID, t.Side, t.Price, t.Size, err)
	}
	if prev, dup := f.byExec[t.ExecID]; dup {
		if prev.Price != t.Price || prev.Size != t.Size || !prev.Time.Equal(t.Time) || prev.Side != t.Side {
			return false, fmt.Errorf("conflicting replay for execId %s", t.ExecID)
		}
		return false, nil
	}
	f.byExec[t.ExecID] = t
	return true, nil
}

// Replay applies a reconnect batch and reports how many were new.
func (f *TradeFeed) Replay(batch []domain.Trade) (added int, err error) {
	for _, t := range batch {
		isNew, err := f.Apply(t)
		if err != nil {
			return added, err
		}
		if isNew {
			added++
		}
	}
	return added, nil
}

func (f *TradeFeed) Trades() []domain.Trade {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]domain.Trade, 0, len(f.byExec))
	for _, t := range f.byExec {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.Before(out[j].Time)
		}
		return out[i].ExecID < out[j].ExecID
	})
	return out
}

type wsTradeData struct {
	Timestamp int64  `json:"T"`
	Symbol    string `json:"s"` // WHY explicit: Go folds "S"/"s"; without this field the symbol overwrites Side (live-caught)
	Side      string `json:"S"`
	Size      string `json:"v"`
	Price     string `json:"p"`
	Id        string `json:"i"`
	Block     bool   `json:"BT"`
}

// ApplyWireMessage maps one public trade message into the feed.
func (f *TradeFeed) ApplyWireMessage(raw []byte) (added int, err error) {
	var w wsWire
	if err := json.Unmarshal(raw, &w); err != nil {
		return 0, fmt.Errorf("wire decode: %w", err)
	}
	var rows []wsTradeData
	if err := json.Unmarshal(w.Data, &rows); err != nil {
		return 0, fmt.Errorf("trade data decode: %w", err)
	}
	batch := make([]domain.Trade, 0, len(rows))
	for pos, r := range rows {
		price, cerr := canon(r.Price)
		if cerr != nil {
			return added, cerr
		}
		size, cerr := canon(r.Size)
		if cerr != nil {
			return added, cerr
		}
		batch = append(batch, domain.Trade{SeriesID: f.seriesID, ExecID: r.Id,
			Time: time.UnixMilli(r.Timestamp).UTC(), Price: price, Size: size,
			Side: r.Side, Block: r.Block, RowPos: int64(pos)})
	}
	return f.Replay(batch)
}
