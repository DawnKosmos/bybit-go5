package outputs

// WHY: outputs owns format profiles and atomic publication over reading
// ports only (01 boundary). A partial projection never mutates its
// source snapshot (06 A5 acceptance).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Supported dataset profiles (04). Legacy is deliberately absent: it is
// locked until an external consumer contract exists (09 R3).
var DatasetProfiles = map[string]bool{"new-csv": true, "parquet": true, "ml-parquet": true}

// AnalysisProfiles render bounded aggregate results only (03: recipe
// exports never carry raw datasets).
var AnalysisProfiles = map[string]bool{"analysis-json": true, "analysis-csv": true}

// WriteAnalysisCSV renders quality/profile rows as CSV (fixed column
// order; window flattened). WHY fixed: aggregate results are compared
// byte-wise across offline runs.
func WriteAnalysisCSV(rows []map[string]any) ([]byte, error) {
	cols := []string{"seriesId", "windowStart", "windowEnd", "metricId", "metricVersion", "value", "unit", "validCount", "excludedCount", "reason"}
	var buf bytes.Buffer
	buf.WriteString(strings.Join(cols, ",") + "\n")
	cell := func(v any) string {
		switch t := v.(type) {
		case nil:
			return ""
		case string:
			return csvEscape(t)
		case float64:
			if t == float64(int64(t)) {
				return strconv.FormatInt(int64(t), 10)
			}
			return strconv.FormatFloat(t, 'f', -1, 64)
		default:
			return csvEscape(fmt.Sprint(t))
		}
	}
	for _, row := range rows {
		var cells []string
		for _, c := range cols {
			if c == "windowStart" || c == "windowEnd" {
				key := "start"
				if c == "windowEnd" {
					key = "end"
				}
				v := ""
				if w, ok := row["window"].(map[string]any); ok {
					v = cell(w[key])
				}
				cells = append(cells, v)
				continue
			}
			cells = append(cells, cell(row[c]))
		}
		buf.WriteString(strings.Join(cells, ",") + "\n")
	}
	return buf.Bytes(), nil
}

func csvEscape(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

func barFieldValue(b domain.Bar, field string) (string, error) {
	pres := b.Presence[field]
	if pres != domain.Present {
		return "", nil // missing/null encode empty; the mask is in the manifest
	}
	switch field {
	case "open":
		return b.Open, nil
	case "high":
		return b.High, nil
	case "low":
		return b.Low, nil
	case "close":
		return b.Close, nil
	case "volume":
		return b.Volume, nil
	case "turnover":
		return b.Turnover, nil
	}
	return "", fmt.Errorf("unknown bar field: %s", field)
}

func sortedBars(bars []domain.Bar) []domain.Bar {
	out := append([]domain.Bar(nil), bars...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SeriesID != out[j].SeriesID {
			return out[i].SeriesID < out[j].SeriesID
		}
		return out[i].OpenTime.Before(out[j].OpenTime)
	})
	return out
}

// WriteNewCSV renders the new-CSV profile (04): UTF-8, LF, comma, decimal
// point, UTC, header row, field order = caller selection order.
func WriteNewCSV(bars []domain.Bar, fields []string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(strings.Join(fields, ",") + "\n")
	for _, b := range sortedBars(bars) {
		parts := make([]string, 0, len(fields)+1)
		for _, f := range fields {
			if f == "openTime" {
				parts = append(parts, domain.FormatUTC(b.OpenTime))
				continue
			}
			if f == "seriesId" {
				parts = append(parts, b.SeriesID)
				continue
			}
			v, err := barFieldValue(b, f)
			if err != nil {
				return nil, err
			}
			if strings.ContainsAny(v, ",\"\n") {
				return nil, fmt.Errorf("value for %s needs quoting (profile forbids): %q", f, v)
			}
			parts = append(parts, v)
		}
		buf.WriteString(strings.Join(parts, ",") + "\n")
	}
	return buf.Bytes(), nil
}

// WriteParquet renders bars through the injected writer (storage schema).
// WHY injection: outputs must not import storage (would cycle via app).
type BarsWriter func(w io.Writer, bars []domain.Bar) error

func WriteParquet(bars []domain.Bar, wf BarsWriter) ([]byte, error) {
	if wf == nil {
		return nil, fmt.Errorf("parquet writer not configured")
	}
	var buf bytes.Buffer
	if err := wf(&buf, bars); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ContentHashBars hashes canonical typed rows with length prefixes
// (04): same content => same hash regardless of file splitting.
func ContentHashBars(bars []domain.Bar, fields []string) (string, error) {
	h := sha256.New()
	for _, b := range sortedBars(bars) {
		fmt.Fprintf(h, "row%d|%s|", len(b.SeriesID), b.SeriesID)
		_, _ = h.Write([]byte(domain.FormatUTC(b.OpenTime)))
		for _, f := range fields {
			var v string
			var err error
			if f == "openTime" {
				v = domain.FormatUTC(b.OpenTime)
			} else if f == "seriesId" {
				v = b.SeriesID
			} else {
				v, err = barFieldValue(b, f)
				if err != nil {
					return "", err
				}
			}
			pres := byte('1')
			if f != "openTime" && f != "seriesId" {
				switch b.Presence[f] {
				case domain.Missing:
					pres = 'm'
				case domain.Null:
					pres = 'n'
				}
			}
			fmt.Fprintf(h, "|%c%d:%s", pres, len(v), v)
		}
		h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Fingerprint is the dataset fingerprint of 04: SHA-256 over canonical
// JSON of logical parent hashes, profile/schema, recipe and content hash.
// Runtime/job/physical paths are excluded by construction.
func Fingerprint(profile string, parentHashes, fields []string, contentHash string) string {
	parents := append([]string(nil), parentHashes...)
	sort.Strings(parents)
	h := sha256.New()
	fmt.Fprintf(h, `{"profile":%q,"fields":[%s],"parents":[%s],"contentHash":%q}`,
		profile, quotedJoin(fields), quotedJoin(parents), contentHash)
	return hex.EncodeToString(h.Sum(nil))
}

func quotedJoin(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = strconv.Quote(s)
	}
	return strings.Join(parts, ",")
}
