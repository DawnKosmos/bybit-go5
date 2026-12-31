package compute

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// CuratedRow is one row of a curation pipeline (04 "Vom Bestand zum
// Export"). WHY generic rows instead of domain.Bar: derived indicator
// fields, impute masks and split labels have no bar-contract home.
type CuratedRow struct {
	SeriesID     string                     `json:"seriesId"`
	OpenTime     time.Time                  `json:"openTime"`
	EndExclusive time.Time                  `json:"endExclusive"`
	Values       map[string]string          `json:"values"`
	Presence     map[string]domain.Presence `json:"presence"`
	Final        bool                       `json:"final"`
	Imputed      map[string]bool            `json:"imputed,omitempty"`
	Split        string                     `json:"split,omitempty"`
}

func (r CuratedRow) ID() string {
	return r.SeriesID + "@" + domain.FormatUTC(r.OpenTime)
}

// BarFields are the six bar-contract fields a curation may address.
var BarFields = []string{"open", "high", "low", "close", "volume", "turnover"}

func BarsToRows(bars []domain.Bar) []CuratedRow {
	rows := make([]CuratedRow, 0, len(bars))
	for _, b := range bars {
		row := CuratedRow{
			SeriesID: b.SeriesID, OpenTime: b.OpenTime, EndExclusive: b.EndExclusive,
			Values: map[string]string{}, Presence: map[string]domain.Presence{},
			Final: b.Final, Imputed: map[string]bool{},
		}
		for _, f := range BarFields {
			p, ok := b.Presence[f]
			if !ok {
				p = domain.Missing // absent map entry is NOT present (0 would lie)
			}
			row.Presence[f] = p
			if p == domain.Present {
				row.Values[f] = barField(b, f)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func RowsToBars(rows []CuratedRow) []domain.Bar {
	bars := make([]domain.Bar, 0, len(rows))
	for _, r := range rows {
		b := domain.Bar{
			SeriesID: r.SeriesID, OpenTime: r.OpenTime, EndExclusive: r.EndExclusive,
			Presence: map[string]domain.Presence{}, Final: r.Final,
		}
		for _, f := range BarFields {
			b.Presence[f] = r.Presence[f]
			if r.Presence[f] == domain.Present {
				switch f {
				case "open":
					b.Open = r.Values[f]
				case "high":
					b.High = r.Values[f]
				case "low":
					b.Low = r.Values[f]
				case "close":
					b.Close = r.Values[f]
				case "volume":
					b.Volume = r.Values[f]
				case "turnover":
					b.Turnover = r.Values[f]
				}
			}
		}
		bars = append(bars, b)
	}
	return bars
}
