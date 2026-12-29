package compute

// WHY compute is a separate package (01 boundary): quality rules know
// domain + reading ports only, never providers or storage layout.

import (
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type MetricDef struct {
	ID      string
	Version int64
	Unit    string
	Kind    string // ratio|count
}

var Metrics = map[string]MetricDef{
	"slot-coverage":     {ID: "slot-coverage", Version: 1, Unit: "ratio", Kind: "ratio"},
	"field-missing":     {ID: "field-missing", Version: 1, Unit: "ratio", Kind: "ratio"},
	"ohlcv-violations":  {ID: "ohlcv-violations", Version: 1, Unit: "count", Kind: "count"},
	"duplicate-count":   {ID: "duplicate-count", Version: 1, Unit: "count", Kind: "count"},
	"observed-count":    {ID: "observed-count", Version: 1, Unit: "count", Kind: "count"},
	"final-count":       {ID: "final-count", Version: 1, Unit: "count", Kind: "count"},
	"revision-count":    {ID: "revision-count", Version: 1, Unit: "count", Kind: "count"},
	"price-min":         {ID: "price-min", Version: 1, Unit: "price", Kind: "decimal"},
	"price-p50":         {ID: "price-p50", Version: 1, Unit: "price", Kind: "decimal"},
	"price-p95":         {ID: "price-p95", Version: 1, Unit: "price", Kind: "decimal"},
	"price-max":         {ID: "price-max", Version: 1, Unit: "price", Kind: "decimal"},
	"volume-min":        {ID: "volume-min", Version: 1, Unit: "quantity", Kind: "decimal"},
	"volume-p50":        {ID: "volume-p50", Version: 1, Unit: "quantity", Kind: "decimal"},
	"volume-p95":        {ID: "volume-p95", Version: 1, Unit: "quantity", Kind: "decimal"},
	"volume-max":        {ID: "volume-max", Version: 1, Unit: "quantity", Kind: "decimal"},
	"return-volatility": {ID: "return-volatility", Version: 1, Unit: "log-return", Kind: "decimal"},
	"latency-median-ms": {ID: "latency-median-ms", Version: 1, Unit: "ms", Kind: "decimal"},
	"latency-p95-ms":    {ID: "latency-p95-ms", Version: 1, Unit: "ms", Kind: "decimal"},
}

type QualityRow struct {
	SeriesID      string       `json:"seriesId"`
	Window        domain.Range `json:"window"`
	MetricID      string       `json:"metricId"`
	MetricVersion int64        `json:"metricVersion"`
	Value         any          `json:"value"` // string ratio | int64 count | nil
	Unit          string       `json:"unit"`
	ValidCount    int          `json:"validCount"`
	ExcludedCount int          `json:"excludedCount"`
	// WHY fieldId/missingCount/nullCount/observedRows (Fixplan
	// infokarte-unbekannt §2): strukturierte Feldwerte je (Stand, Feld)
	// statt nur Reason-Text. Fehlend, explizit leer (null) und ungeprüft
	// bleiben unterscheidbar; bei 0 Zeilen trägt die Zeile trotzdem die
	// stabile Feldkennung. Bestehende Felder bleiben unverändert.
	FieldID      string   `json:"fieldId,omitempty"`
	MissingCount int      `json:"missingCount"`
	NullCount    int      `json:"nullCount"`
	ObservedRows int      `json:"observedRows"`
	Reason       *string  `json:"reason"`
	EvidenceIDs  []string `json:"evidenceIds"`
}

func strptr(s string) *string { return &s }

// ComputeQuality evaluates registered metrics over bar rows.
// fieldIDs applies to field-missing (default: turnover). Unknown metric
// IDs are an input error — never silently skipped (04 metric registry).
func ComputeQuality(bars []domain.Bar, window domain.Range, listingStart time.Time, listingKnown bool, metricIDs, fieldIDs []string, evidence []string) ([]QualityRow, error) {
	if len(fieldIDs) == 0 {
		fieldIDs = []string{"turnover"}
	}
	var rows []QualityRow
	inWindow := make([]domain.Bar, 0, len(bars))
	for _, b := range bars {
		if !b.OpenTime.Before(window.Start) && b.OpenTime.Before(window.End) {
			inWindow = append(inWindow, b)
		}
	}
	seriesID := ""
	if len(inWindow) > 0 {
		seriesID = inWindow[0].SeriesID
	}
	for _, id := range metricIDs {
		def, ok := Metrics[id]
		if !ok {
			return nil, fmt.Errorf("unknown metric id: %s", id)
		}
		row := QualityRow{
			SeriesID: seriesID, Window: window, MetricID: id,
			MetricVersion: def.Version, Unit: def.Unit, EvidenceIDs: evidence,
		}
		switch id {
		case "slot-coverage":
			rep := domain.CheckSlots(window, listingStart, time.Time{}, openTimes(inWindow))
			row.ValidCount = rep.Observed
			row.ExcludedCount = rep.Expected - rep.Observed
			if rep.Coverage != nil {
				row.Value = *rep.Coverage
			} else {
				row.Reason = strptr(rep.Reason)
			}
		case "field-missing":
			// Per first requested field; several fields are evaluated by
			// the caller issuing one metric row per field via fieldIDs[0]
			// semantics documented in the handler (04: beide Ursachen
			// getrennt — missing vs null counted in Reason detail).
			f := fieldIDs[0]
			missing, nulls := 0, 0
			for _, b := range inWindow {
				switch b.Presence[f] {
				case domain.Missing:
					missing++
				case domain.Null:
					nulls++
				}
			}
			row.ValidCount = len(inWindow) - missing - nulls
			row.ExcludedCount = missing + nulls
			// WHY strukturierte Zähler + stabile Feldkennung auch bei
			// 0 Zeilen (Fixplan §2): der alte Reason "no observed rows"
			// verlor die Feldkennung, das Frontend ordnete die Zeile
			// keinem Feld zu und zeigte "unbekannt" je Feld statt
			// "keine auswertbaren Zeilen" je Abschnitt.
			row.FieldID = f
			row.MissingCount = missing
			row.NullCount = nulls
			row.ObservedRows = len(inWindow)
			if len(inWindow) > 0 {
				ratio := ratioOf(missing+nulls, len(inWindow))
				row.Value = ratio
				row.Reason = strptr(fmt.Sprintf("missing=%d null=%d field=%s", missing, nulls, f))
			} else {
				row.Reason = strptr(fmt.Sprintf("missing=0 null=0 field=%s no observed rows", f))
			}
		case "ohlcv-violations":
			v := 0
			for _, b := range inWindow {
				if b.Presence["open"] == domain.Present && b.Presence["high"] == domain.Present &&
					b.Presence["low"] == domain.Present && b.Presence["close"] == domain.Present {
					if !(domain.DecimalLE(b.Low, b.Open) && domain.DecimalLE(b.Low, b.Close) &&
						domain.DecimalGE(b.High, b.Open) && domain.DecimalGE(b.High, b.Close)) {
						v++
					}
				}
			}
			row.Value = int64(v)
			row.ValidCount = len(inWindow) - v
			row.ExcludedCount = v
		case "duplicate-count":
			seen := map[time.Time]int{}
			dups := 0
			for _, b := range inWindow {
				seen[b.OpenTime]++
				if seen[b.OpenTime] > 1 {
					dups++
				}
			}
			row.Value = int64(dups)
			row.ValidCount = len(seen)
			row.ExcludedCount = dups
		case "observed-count":
			row.Value = int64(len(inWindow))
			row.ValidCount = len(inWindow)
		case "final-count":
			n := 0
			for _, b := range inWindow {
				if b.Final {
					n++
				}
			}
			row.Value = int64(n)
			row.ValidCount = n
			row.ExcludedCount = len(inWindow) - n
		case "revision-count":
			// 04: identical extras are duplicates (duplicate-count);
			// differing rewrites of the same slot are revisions.
			first := map[time.Time]domain.Bar{}
			revs := 0
			for _, b := range inWindow {
				prev, seen := first[b.OpenTime]
				if !seen {
					first[b.OpenTime] = b
					continue
				}
				if barTuple(prev) != barTuple(b) {
					revs++
				}
			}
			row.Value = int64(revs)
			row.ValidCount = len(first)
			row.ExcludedCount = revs
		case "price-min", "price-p50", "price-p95", "price-max",
			"volume-min", "volume-p50", "volume-p95", "volume-max":
			// 04 distribution over close (price) / volume, nearest-rank
			// percentiles on exact decimal strings — no float involved.
			field := "close"
			if id[:6] == "volume" {
				field = "volume"
			}
			vals := presentValues(inWindow, field)
			row.ValidCount = len(vals)
			row.ExcludedCount = len(inWindow) - len(vals)
			if len(vals) == 0 {
				row.Reason = strptr("no present " + field + " values")
				break
			}
			switch id {
			case "price-min", "volume-min":
				row.Value = vals[0]
			case "price-max", "volume-max":
				row.Value = vals[len(vals)-1]
			case "price-p50", "volume-p50":
				row.Value = percentile(vals, 50)
			case "price-p95", "volume-p95":
				row.Value = percentile(vals, 95)
			}
		case "return-volatility":
			// 04: sample stddev of log returns over (last) 20 valid
			// consecutive returns. WHY float64: the logarithm is
			// irrational; rendered once at scale 18 (deterministic
			// for identical inputs on one Go math implementation).
			rets := logReturns(inWindow)
			row.ValidCount = len(rets)
			row.ExcludedCount = len(inWindow) - len(rets)
			if len(rets) < 2 {
				row.Reason = strptr("fewer than 2 consecutive valid returns")
				break
			}
			if len(rets) > 20 {
				rets = rets[len(rets)-20:]
			}
			row.Value = formatFloat18(sampleStdDev(rets))
		case "latency-median-ms", "latency-p95-ms":
			// Bar snapshots carry no publication/receipt times (02 axes
			// exist at capture, not in the bar contract): honest null,
			// never a fabricated latency (04).
			row.Reason = strptr("no publication/receipt times stored for bars")
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func openTimes(bars []domain.Bar) []time.Time {
	out := make([]time.Time, 0, len(bars))
	for _, b := range bars {
		out = append(out, b.OpenTime)
	}
	return out
}

func ratioOf(num, den int) string {
	if den == 0 {
		return "0"
	}
	s, err := domain.CanonicalDecimal(fmt.Sprintf("%d.%010d", num*10000000000/den/10000000000, (num*10000000000/den)%10000000000))
	if err == nil {
		return s
	}
	// Fallback exact scaling (num/den < 1 in all metric uses).
	scaled := int64(num) * 10000000000 / int64(den)
	str := fmt.Sprintf("0.%010d", scaled)
	c, _ := domain.CanonicalDecimal(str)
	return c
}
