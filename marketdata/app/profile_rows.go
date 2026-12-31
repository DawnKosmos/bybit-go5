package app

// WHY this file holds the pure row/stock algebra separately from the
// operation handlers: merging overlapping publications by dataset key,
// computing field occupancy and occupied ranges are deterministic rules
// that must fail hard on regression via unit tests (coding-best-practice §4).

import (
	"sort"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ProfileRow is the canonical row of a stored profile artifact (bar, CSV
// or ML example) projected onto its dataset key and field values.
// WHY Order: newer publications win on the same dataset key without
// deleting older artifacts (02: alter Snapshot bleibt).
type ProfileRow struct {
	SeriesID string
	OpenTime time.Time
	Fields   map[string]string
	Presence map[string]domain.Presence
	Source   string
	Order    int64
}

func (r ProfileRow) key() string { return r.SeriesID + "|" + domain.FormatUTC(r.OpenTime) }

// ProfilePublication is one durable, verified artifact bound to a target.
type ProfilePublication struct {
	PubID        string       `json:"pubId"`
	TargetKey    string       `json:"targetKey"`
	ProviderID   string       `json:"providerId"`
	CapabilityID string       `json:"capabilityId"`
	SeriesID     string       `json:"seriesId"`
	Interval     string       `json:"interval"`
	Profile      string       `json:"profile"`
	Params       string       `json:"profileParams"`
	FieldSchema  []string     `json:"fieldSchema"`
	Range        domain.Range `json:"range"`
	ArtifactHash string       `json:"artifactHash"`
	Rows         int          `json:"rows"`
	CreatedAt    string       `json:"createdAt"`
}

// ProfileFieldStock reports verified field occupancy for one field.
// WHY State separates missing column, missing individual values, empty
// stock and failed measurement — none of them is a zero measurement.
type ProfileFieldStock struct {
	Field          string `json:"field"`
	State          string `json:"state"` // present|missing_values|missing_column|empty|unavailable
	PresentValues  int    `json:"presentValues"`
	NullValues     int    `json:"nullValues"`
	MissingValues  int    `json:"missingValues"`
	ObservedRows   int    `json:"observedRows"`
	Unit           string `json:"unit,omitempty"`
	Reason         string `json:"reason,omitempty"`
	ColumnObserved bool   `json:"columnObserved"`
}

// ProfileStockResult is the profile_stock_get payload.
type ProfileStockResult struct {
	Target       ProfileTarget           `json:"target"`
	Status       string                  `json:"status"` // ready|empty|unavailable
	Reason       string                  `json:"reason,omitempty"`
	Rows         int                     `json:"rows"`
	Duplicates   int                     `json:"duplicates"`
	Occupied     []domain.Range          `json:"occupied"`
	Expected     int                     `json:"expectedSlots"`
	Observed     int                     `json:"observedSlots"`
	Denominator  bool                    `json:"denominatorOk"`
	Gaps         []domain.Range          `json:"gaps"`
	Coverage     *string                 `json:"coverage,omitempty"`
	ListingState string                  `json:"listingState,omitempty"`
	Signatures   []string                `json:"signatures"`
	Fields       []ProfileFieldStock     `json:"fields"`
	Publications []ProfilePublication    `json:"publications"`
	FieldRules   []ProfileFieldRule      `json:"fieldRules"`
}

// mergeProfileRows merges row sets by (seriesId, openTime), newest order
// wins. WHY: repeated or overlapping exports must never inflate the row
// count; within one order, explicit Present beats Missing/Null so a valid
// value from an earlier page of the same publication is not lost.
func mergeProfileRows(sets ...[]ProfileRow) ([]ProfileRow, int) {
	merged := map[string]ProfileRow{}
	duplicates := 0
	for _, rows := range sets {
		for _, r := range rows {
			key := r.key()
			cur, exists := merged[key]
			if !exists {
				merged[key] = r
				continue
			}
			duplicates++
			// WHY (newer, older): the higher-order row is authoritative.
			// Reversed arguments silently let an older publication win on
			// overlapping keys, leaving stale missing values after a load.
			if r.Order > cur.Order {
				merged[key] = mergeRowValues(r, cur)
			} else if r.Order == cur.Order {
				merged[key] = mergeRowValues(cur, r)
			}
		}
	}
	out := make([]ProfileRow, 0, len(merged))
	for _, r := range merged {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].OpenTime.Before(out[j].OpenTime) || out[i].SeriesID < out[j].SeriesID
	})
	return out, duplicates
}

// mergeRowValues keeps the newest row's provenance and fills only gaps
// with older valid values; null/zero stays distinct from missing.
func mergeRowValues(newer, older ProfileRow) ProfileRow {
	out := ProfileRow{
		SeriesID: newer.SeriesID, OpenTime: newer.OpenTime,
		Source: newer.Source, Order: newer.Order,
		Fields: map[string]string{}, Presence: map[string]domain.Presence{},
	}
	for f, v := range newer.Fields {
		out.Fields[f], out.Presence[f] = v, newer.Presence[f]
	}
	for f, v := range older.Fields {
		if _, ok := out.Fields[f]; !ok {
			out.Fields[f], out.Presence[f] = v, older.Presence[f]
		}
	}
	return out
}

// filterProfileRows keeps rows inside the half-open selected window.
// WHY overhanging rows from a wider artifact belong to another window
// and must never be counted here (02 out-of-request overhang).
func filterProfileRows(rows []ProfileRow, r domain.Range) []ProfileRow {
	out := make([]ProfileRow, 0, len(rows))
	for _, row := range rows {
		if !row.OpenTime.Before(r.Start) && row.OpenTime.Before(r.End) {
			out = append(out, row)
		}
	}
	return out
}

// computeFieldStock evaluates one field over distinct in-window rows.
// WHY zero ("0") is Present: only Presence Missing/Null is a missing value.
func computeFieldStock(field, unit string, rows []ProfileRow) ProfileFieldStock {
	st := ProfileFieldStock{Field: field, Unit: unit, State: "empty"}
	for _, r := range rows {
		_, hasCol := r.Fields[field]
		_, hasPres := r.Presence[field]
		if hasCol || hasPres {
			st.ColumnObserved = true
		}
		if !hasPres {
			if hasCol && strings.TrimSpace(r.Fields[field]) != "" {
				st.PresentValues++
			} else {
				st.MissingValues++
			}
			continue
		}
		switch r.Presence[field] {
		case domain.Present:
			st.PresentValues++
		case domain.Null:
			st.NullValues++
		default:
			st.MissingValues++
		}
	}
	st.ObservedRows = st.PresentValues + st.NullValues + st.MissingValues
	switch {
	case st.ObservedRows == 0:
		st.State = "empty"
	case !st.ColumnObserved:
		st.State = "missing_column"
		st.Reason = "Feldspalte fehlt im gespeicherten Ziel"
	case st.MissingValues > 0 || st.NullValues > 0:
		st.State = "missing_values"
		st.Reason = "Einzelwerte fehlen oder sind explizit null"
	default:
		st.State = "present"
	}
	return st
}

// barToProfileRow projects one published parquet bar onto the canonical
// profile row. WHY presence is copied verbatim: a missing or explicit-null
// turnover stays distinguishable from a numeric zero.
func barToProfileRow(b domain.Bar, source string, order int64) ProfileRow {
	row := ProfileRow{
		SeriesID: b.SeriesID, OpenTime: b.OpenTime, Source: source, Order: order,
		Fields: map[string]string{
			"openTime": domain.FormatUTC(b.OpenTime), "seriesId": b.SeriesID,
		},
		Presence: map[string]domain.Presence{
			"openTime": domain.Present, "seriesId": domain.Present,
		},
	}
	values := map[string]string{
		"open": b.Open, "high": b.High, "low": b.Low,
		"close": b.Close, "volume": b.Volume, "turnover": b.Turnover,
	}
	for name, v := range values {
		pres, ok := b.Presence[name]
		if !ok {
			pres = domain.Missing
		}
		row.Presence[name] = pres
		if pres == domain.Present {
			row.Fields[name] = v
		}
	}
	return row
}

// stockReport computes expected/observed/gaps and occupied ranges from
// verified distinct rows, using only confirmed listing evidence.
func stockReport(r domain.Range, listing time.Time, rows []ProfileRow) (domain.SlotReport, []domain.Range) {
	times := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		times = append(times, row.OpenTime)
	}
	rep := domain.CheckSlots(r, listing, time.Time{}, times)
	return rep, minuteRanges(times)
}
