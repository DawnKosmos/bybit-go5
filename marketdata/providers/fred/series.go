package fred

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

// SeriesInfo beschreibt eine FRED-Serie (Discovery/Metadaten).
// WHY exakte Strings: Einheiten, Frequenz und Daten bleiben überliefert,
// nicht in Fließkomma oder Bar-Semantik umgedeutet (§7.4).
type SeriesInfo struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Units            string `json:"units"`
	Frequency        string `json:"frequency"`
	ObservationStart string `json:"observation_start"`
	ObservationEnd   string `json:"observation_end"`
	RealtimeStart    string `json:"realtime_start"`
	RealtimeEnd      string `json:"realtime_end"`
	LastUpdated      string `json:"last_updated"`
	Popularity       int    `json:"popularity"`
	Notes            string `json:"notes"`
	SeriesID         string `json:"seriesId,omitempty"`
	ProviderID       string `json:"providerId,omitempty"`
	CapabilityID     string `json:"capabilityId,omitempty"`
}

// Observation ist ein elaborierter Wert ("Vintage") zu einem Datum.
// WHY Present getrennt: FRED markiert fehlende Werte mit "." — das ist
// kein numerischer 0-Wert (Presence-Regel §4.2).
type Observation struct {
	Date          string `json:"date"`
	Value         string `json:"value"`
	Present       bool   `json:"present"`
	RealtimeStart string `json:"realtime_start"`
	RealtimeEnd   string `json:"realtime_end"`
}

type seriesEnvelope struct {
	Seriess []SeriesInfo `json:"seriess"`
	Error   struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type observationsEnvelope struct {
	Observations []struct {
		Date          string `json:"date"`
		Value         string `json:"value"`
		RealtimeStart string `json:"realtime_start"`
		RealtimeEnd   string `json:"realtime_end"`
	} `json:"observations"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// SearchSeries fragt /series/search ab (Discovery). Ohne Key kein Netz;
// Fehlertexte sind redigiert.
func (a *Client) SearchSeries(ctx context.Context, text string) ([]SeriesInfo, Capture, error) {
	if strings.TrimSpace(text) == "" {
		return nil, Capture{}, fmt.Errorf("fred: search_text erforderlich")
	}
	q := url.Values{"search_text": {strings.TrimSpace(text)}}
	capb, body, err := a.get(ctx, "/series/search", q)
	if err != nil {
		return nil, capb, err
	}
	var env seriesEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, capb, fmt.Errorf("fred series/search decode (raw capture retained): %w", err)
	}
	if env.Error.Message != "" {
		return nil, capb, fmt.Errorf("fred series/search error %d: %s", env.Error.Code, env.Error.Message)
	}
	out := stampSeries(env.Seriess, SearchCapabilityID)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, capb, nil
}

// SeriesMetadata fragt /series für eine einzelne Serie ab.
func (a *Client) SeriesMetadata(ctx context.Context, seriesID string) (SeriesInfo, Capture, error) {
	if strings.TrimSpace(seriesID) == "" {
		return SeriesInfo{}, Capture{}, fmt.Errorf("fred: series_id erforderlich")
	}
	capb, body, err := a.get(ctx, "/series", url.Values{"series_id": {strings.TrimSpace(seriesID)}})
	if err != nil {
		return SeriesInfo{}, capb, err
	}
	var env seriesEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return SeriesInfo{}, capb, fmt.Errorf("fred series decode (raw capture retained): %w", err)
	}
	if env.Error.Message != "" {
		return SeriesInfo{}, capb, fmt.Errorf("fred series error %d: %s", env.Error.Code, env.Error.Message)
	}
	stamped := stampSeries(env.Seriess, MetadataCapabilityID)
	if len(stamped) == 0 {
		return SeriesInfo{}, capb, fmt.Errorf("fred series %q nicht im Antwortbeleg", seriesID)
	}
	return stamped[0], capb, nil
}

// Observations liefert Vintage-Werte im halboffenen Datumsfenster
// [start,end). WHY realtime_start/end als Vintage-Fenster an FRED: die
// Veröffentlichungsstände sind die eigentliche Historie (round-one-map),
// nicht nur der aktuelle Wert einer Serie.
func (a *Client) Observations(ctx context.Context, seriesID string, start, end time.Time, realtimeStart, realtimeEnd string) ([]Observation, Capture, error) {
	if strings.TrimSpace(seriesID) == "" {
		return nil, Capture{}, fmt.Errorf("fred: series_id erforderlich")
	}
	q := url.Values{"series_id": {strings.TrimSpace(seriesID)}}
	if realtimeStart != "" {
		q.Set("realtime_start", realtimeStart)
	}
	if realtimeEnd != "" {
		q.Set("realtime_end", realtimeEnd)
	}
	if !start.IsZero() {
		q.Set("observation_start", start.UTC().Format("2006-01-02"))
	}
	if !end.IsZero() {
		q.Set("observation_end", end.UTC().Format("2006-01-02"))
	}
	capb, body, err := a.get(ctx, "/series/observations", q)
	if err != nil {
		return nil, capb, err
	}
	var env observationsEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, capb, fmt.Errorf("fred series/observations decode (raw capture retained): %w", err)
	}
	if env.Error.Message != "" {
		return nil, capb, fmt.Errorf("fred series/observations error %d: %s", env.Error.Code, env.Error.Message)
	}
	out := make([]Observation, 0, len(env.Observations))
	for _, row := range env.Observations {
		// WHY halboffene Grenze lokal erneut prüfen: FRED observation_end
		// ist inklusiv, der Pipeline-Vertrag ist [start,end) (02 F7).
		if !start.IsZero() && row.Date < start.UTC().Format("2006-01-02") {
			continue
		}
		if !end.IsZero() && !(row.Date < end.UTC().Format("2006-01-02")) {
			continue
		}
		v := strings.TrimSpace(row.Value)
		out = append(out, Observation{
			Date: row.Date, Value: v, Present: v != "" && v != ".",
			RealtimeStart: row.RealtimeStart, RealtimeEnd: row.RealtimeEnd,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RealtimeStart != out[j].RealtimeStart {
			return out[i].RealtimeStart < out[j].RealtimeStart
		}
		if out[i].RealtimeEnd != out[j].RealtimeEnd {
			return out[i].RealtimeEnd < out[j].RealtimeEnd
		}
		return out[i].Date < out[j].Date
	})
	return out, capb, nil
}

func stampSeries(rows []SeriesInfo, capabilityID string) []SeriesInfo {
	out := make([]SeriesInfo, 0, len(rows))
	for _, s := range rows {
		s.ProviderID = "fred"
		s.CapabilityID = capabilityID
		s.SeriesID = "ser_fred_" + s.ID
		out = append(out, s)
	}
	return out
}
