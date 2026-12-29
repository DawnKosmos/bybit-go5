package storage

import (
	"bytes"
	"database/sql"
	"os"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Instruments and published bar objects backing the A4 planner's
// coverage source. WHY listing epoch in the catalog: expected-slot
// denominators must come from evidence (02 F7), never from a guess.

func (s *Store) RegisterInstrument(seriesID, symbol string, listingStart time.Time) error {
	_, err := s.DB.Exec(`INSERT INTO instruments(series_id,symbol,listing_start_ms) VALUES(?,?,?)
		ON CONFLICT(series_id) DO NOTHING`, seriesID, symbol, listingStart.UnixMilli())
	return err
}

func (s *Store) RegisterDiscoveredInstruments(items []app.InstrumentInfo) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// WHY Bindung mitschreiben (Plan §4.5): provider_id/capability_id
	// kommen aus der gestempelten Instrumentenzeile; Altbestandszeilen
	// ohne Bindung bleiben '' und fallen im Planner auf Legacy zurück.
	stmt, err := tx.Prepare(`INSERT INTO instruments(series_id,symbol,listing_start_ms,provider_id,capability_id) VALUES(?,?,0,?,?)
  ON CONFLICT(series_id) DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, item := range items {
		if _, err := stmt.Exec(item.InstrumentID, item.Symbol, item.ProviderID, item.CapabilityID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// InstrumentBinding liefert die persistierte Provider-Bindung einer
// Serie. ok=false bei fehlender Zeile oder leerer Bindung (Altbestand
// vor der Spalten-Migration) — der Planner entscheidet den Fallback.
func (s *Store) InstrumentBinding(seriesID string) (providerID, capabilityID string, ok bool) {
	err := s.DB.QueryRow(`SELECT provider_id, capability_id FROM instruments WHERE series_id=?`, seriesID).
		Scan(&providerID, &capabilityID)
	if err != nil || providerID == "" {
		return "", "", false
	}
	return providerID, capabilityID, true
}

func (s *Store) InstrumentSymbol(seriesID string) (string, bool) {
	var sym string
	err := s.DB.QueryRow(`SELECT symbol FROM instruments WHERE series_id=?`, seriesID).Scan(&sym)
	if err == sql.ErrNoRows {
		return "", false
	}
	return sym, err == nil
}

func (s *Store) ListingStart(seriesID string) (time.Time, bool) {
	t, state, _ := s.ListingEvidence(seriesID)
	return t, state == ListingConfirmed
}

// ListingState trennt die drei "unbekannt"-Fälle, die ListingStart zu
// einem bool kollabiert (Fixplan infokarte-unbekannt §3): Lesefehler,
// fehlende Registrierung und registriert-ohne-Listing brauchen je eine
// eigene, sichtbare Korrektur statt eines stillen Fallbacks. WHY Alias
// auf app.ListingState: Port (app) und Implementierung (storage) müssen
// exakt denselben Typ tragen, storage importiert bereits app.
type ListingState = app.ListingState

const (
	ListingConfirmed     = app.ListingConfirmed
	ListingMissing       = app.ListingMissing
	ListingNotRegistered = app.ListingNotRegistered
	ListingReadError     = app.ListingReadError
)

// ListingEvidence is the separated evidence read behind ListingStart.
// WHY additive neben ListingStart: bestehende Aufrufer (Planner,
// Analyse, Export) behalten ihre bool-Semantik; nur coverage_get
// braucht die getrennten Gründe für Anzeige und Freigabe.
func (s *Store) ListingEvidence(seriesID string) (time.Time, ListingState, error) {
	var ms int64
	err := s.DB.QueryRow(`SELECT listing_start_ms FROM instruments WHERE series_id=?`, seriesID).Scan(&ms)
	if err == sql.ErrNoRows {
		return time.Time{}, ListingNotRegistered, nil
	}
	if err != nil {
		return time.Time{}, ListingReadError, err
	}
	if ms == 0 {
		return time.Time{}, ListingMissing, nil
	}
	return time.UnixMilli(ms).UTC(), ListingConfirmed, nil
}

func (s *Store) RegisterBarsObject(seriesID, hash string, start, end time.Time) error {
	_, err := s.DB.Exec(`INSERT INTO bar_objects(hash,series_id,start_ms,end_ms) VALUES(?,?,?,?)
		ON CONFLICT(hash) DO NOTHING`, hash, seriesID, start.UnixMilli(), end.UnixMilli())
	return err
}

// FinalBarTimes returns open times of FINAL bars of a series inside r,
// read back from the published Parquet objects (never from the journal).
func (s *Store) FinalBarTimes(seriesID string, r domain.Range) ([]time.Time, error) {
	rows, err := s.DB.Query(`SELECT hash FROM bar_objects WHERE series_id=? AND end_ms>? AND start_ms<? ORDER BY start_ms`,
		seriesID, r.Start.UnixMilli(), r.End.UnixMilli())
	if err != nil {
		return nil, err
	}
	var hashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return nil, err
		}
		hashes = append(hashes, h)
	}
	rows.Close()
	var out []time.Time
	for _, h := range hashes {
		data, err := os.ReadFile(s.CASPath(h))
		if err != nil {
			return nil, err
		}
		bars, err := ReadBarsParquet(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, b := range bars {
			if b.Final && !b.OpenTime.Before(r.Start) && b.OpenTime.Before(r.End) {
				out = append(out, b.OpenTime)
			}
		}
	}
	return out, nil
}
