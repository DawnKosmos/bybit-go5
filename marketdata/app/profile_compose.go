package app

// WHY composition and rendering are separated from the load job: the
// merge rules (missing vs. full) and format rendering are pure,
// deterministic contracts with explicit anti-regression tests. An
// invalid projection must refuse publication, never overwrite a valid
// stored stock (plan infokarte-profilbestand §4).

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
)

func profileRowToBar(r ProfileRow, iv domain.Interval) (domain.Bar, error) {
	end, err := domain.AddInterval(r.OpenTime, iv)
	if err != nil {
		return domain.Bar{}, err
	}
	b := domain.Bar{
		SeriesID: r.SeriesID, OpenTime: r.OpenTime, EndExclusive: end,
		Presence: map[string]domain.Presence{},
	}
	values := map[string]*string{
		"open": &b.Open, "high": &b.High, "low": &b.Low,
		"close": &b.Close, "volume": &b.Volume, "turnover": &b.Turnover,
	}
	for name, dst := range values {
		p, ok := r.Presence[name]
		if !ok {
			if v, has := r.Fields[name]; has && strings.TrimSpace(v) != "" {
				p = domain.Present
			} else {
				p = domain.Missing
			}
		}
		b.Presence[name] = p
		if p == domain.Present {
			*dst = r.Fields[name]
		}
	}
	if err := b.Validate(iv); err != nil {
		return domain.Bar{}, fmt.Errorf("Zeile %s/%s: %w", r.SeriesID, domain.FormatUTC(r.OpenTime), err)
	}
	return b, nil
}

// selectedValueFields excludes the two structural keys from the selected
// schema; key columns are always present and never fetched as values.
func selectedValueFields(target ProfileTarget) []string {
	out := make([]string, 0, len(target.FieldSchema))
	for _, f := range target.FieldSchema {
		if f != "openTime" && f != "seriesId" {
			out = append(out, f)
		}
	}
	return out
}

// composeProfileRows merges the current target stock with verified bar
// catalog rows (which include suitable existing raw data and any newly
// fetched provider pages). WHY key-by-dataset-key: overlapping exports
// and repeated loads never duplicate rows; unselected fields and other
// ranges/profiles remain untouched.
func composeProfileRows(target ProfileTarget, r domain.Range, strategy string, current, catalog []ProfileRow) []ProfileRow {
	selected := selectedValueFields(target)
	byKey := map[string]ProfileRow{}
	for _, row := range current {
		if !row.OpenTime.Before(r.Start) && row.OpenTime.Before(r.End) {
			byKey[row.key()] = row
		}
	}
	baseOrder := int64(len(byKey)) + 1
	for _, row := range catalog {
		if row.OpenTime.Before(r.Start) || !row.OpenTime.Before(r.End) {
			continue // provider overhang stays out of the requested window
		}
		key := row.key()
		cur, exists := byKey[key]
		if !exists {
			if strategy == "full" && !hasPresentSelected(row, selected) {
				continue // empty provider page must not create a blank row
			}
			copied := row
			copied.Order = baseOrder
			baseOrder++
			byKey[key] = copied
			continue
		}
		merged := cur
		merged.Fields = cloneStringMap(cur.Fields)
		merged.Presence = cloneStringPresence(cur.Presence)
		for _, f := range selected {
			// WHY only Present overwrites: a partial provider answer never
			// destroys an already valid stored value.
			if row.Presence[f] == domain.Present {
				merged.Fields[f] = row.Fields[f]
				merged.Presence[f] = domain.Present
			}
		}
		byKey[key] = merged
	}
	out := make([]ProfileRow, 0, len(byKey))
	for _, row := range byKey {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OpenTime.Before(out[j].OpenTime) })
	return out
}

func hasPresentSelected(row ProfileRow, selected []string) bool {
	for _, f := range selected {
		if row.Presence[f] == domain.Present {
			return true
		}
	}
	return false
}

func cloneStringMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneStringPresence(m map[string]domain.Presence) map[string]domain.Presence {
	out := make(map[string]domain.Presence, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// renderProfileArtifact writes the merged rows in the exact selected
// profile format. WHY explicit format switch: ml-parquet uses the ML
// example schema, not the bar parquet schema (04 F5).
func (s *Service) renderProfileArtifact(target ProfileTarget, rows []ProfileRow) ([]byte, error) {
	iv := domain.Interval(target.Interval)
	bars := make([]domain.Bar, 0, len(rows))
	for _, row := range rows {
		b, err := profileRowToBar(row, iv)
		if err != nil {
			return nil, err
		}
		bars = append(bars, b)
	}
	fields := append([]string{"openTime", "seriesId"}, selectedValueFields(target)...)
	switch target.Profile {
	case ProfileNewCSV:
		return outputs.WriteNewCSV(bars, fields)
	case ProfileParquet:
		if s.ParquetWriter == nil {
			return nil, fmt.Errorf("Parquet-Writer nicht konfiguriert")
		}
		return outputs.WriteParquet(bars, s.ParquetWriter)
	case ProfileMLParquet:
		if s.MLWriter == nil {
			return nil, fmt.Errorf("ML-Parquet-Writer nicht konfiguriert")
		}
		examples := make([]compute.MLExample, 0, len(bars))
		for _, b := range bars {
			ex := compute.MLExample{
				SeriesID: b.SeriesID, DecisionTime: b.OpenTime,
				FeatureStart: b.OpenTime, FeatureBars: 1, Mode: "bar",
				Features: map[string]*string{},
			}
			vals := map[string]string{
				"open": b.Open, "high": b.High, "low": b.Low,
				"close": b.Close, "volume": b.Volume, "turnover": b.Turnover,
			}
			for name, v := range vals {
				if b.Presence[name] == domain.Present {
					val := v
					ex.Features[name] = &val
				}
			}
			examples = append(examples, ex)
		}
		var buf bytes.Buffer
		if err := s.MLWriter(&buf, examples); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, fmt.Errorf("unbekanntes Profil %q", target.Profile)
}

var _ = time.Time{}
