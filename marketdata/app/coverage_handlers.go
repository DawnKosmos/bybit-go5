package app

import (
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Coverage-Abfrage (03): lokale Final-Bar-Abdeckung + Lücken je Serie.
// WHY eigene Datei: handleCoverage ist eine eigenständige Operation
// mit eigener Evidenzlogik (Listing-Evidenz, Raster-Beweis) —
// Auslagerung aus a7_handlers.go hält beide Dateien ≤300 Zeilen
// (Modularisieren statt kürzen, coding-best-practice §1); Logik und
// Kommentare wandern wortgleich, nur die Datei wechselt.

// handleCoverage returns local final-bar coverage + gaps (03). Remote
// intervals stay explicitly NOT_RUN: planning never probes the provider.
func (s *Service) handleCoverage(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.Coverage == nil {
		return nil, domain.Unavailable("coverage_get (no coverage evidence configured)")
	}
	seriesIDs := paramStringList(params, "seriesIds")
	if len(seriesIDs) == 0 || len(seriesIDs) > 20 {
		return nil, domain.InvalidInput("seriesIds", "1-20 seriesIds required")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	out := CoverageResult{Items: []CoverageInterval{}}
	for _, sid := range seriesIDs {
		times, err := s.Coverage.FinalBarTimes(sid, r)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		ci := CoverageInterval{
			SeriesID: sid, Window: r, Local: true, Remote: "NOT_RUN",
			Gaps: []domain.Range{}, Evidence: []string{},
		}
		for _, t := range times {
			ci.Evidence = append(ci.Evidence, fmt.Sprintf("%s@%s", sid, domain.FormatUTC(t)))
		}
		// WHY CheckSlots with zero listing when unknown: it returns
		// denominatorOk=false plus the reason (no gaps, no quote), so
		// the infocard stays neutral instead of inventing slots.
		listing, known := s.Coverage.ListingStart(sid)
		rep := domain.CheckSlots(r, listing, time.Time{}, times)
		// WHY getrennte Listing-Evidenz (Fixplan §3): Lesefehler, fehlende
		// Registrierung und registriert-ohne-Listing sind drei Fälle mit
		// drei Korrekturen; observed/duplicates kommen in allen Fällen
		// aus dem Raster (bestätigter Umfang), ohne Nenner zu erfinden.
		listingState := "confirmed"
		if !known {
			listingState = "missing_listing"
			if ep, ok := any(s.Coverage).(ListingEvidencePort); ok {
				_, state, lerr := ep.ListingEvidence(sid)
				listingState = string(state)
				if lerr != nil {
					rep.Reason = "Listing-Nachweis nicht lesbar. Gespeicherte Minuten sind bestätigt, die übrige Verfügbarkeit ist offen."
				}
			}
		}
		ci.ListingState = listingState
		if !known {
			grid := domain.CheckSlots(r, r.Start, time.Time{}, times)
			rep.Observed, rep.Duplicates = grid.Observed, grid.Duplicates
			_, discovered := s.Coverage.InstrumentSymbol(sid)
			isSpot := false
			if symbol, ok2 := s.Coverage.InstrumentSymbol(sid); ok2 {
				isSpot = sid == "instr_spot_"+symbol
			}
			// WHY Raster-Beweis nur für bestätigte Spot-Zuordnung ohne
			// Listing (Fixplan §3): vollständig belegtes minutengenaues
			// Fenster darf denominatorOk aus dem Raster ableiten;
			// sonst bleibt der bestätigte Umfang mit offener Ursache.
			if listingState == "missing_listing" && discovered && isSpot &&
				grid.Expected > 0 && len(grid.Gaps) == 0 && grid.Observed == grid.Expected && grid.Duplicates == 0 {
				rep = grid
			} else if listingState == "missing_listing" {
				rep.Reason = "Listing-Datum fehlt. Gespeicherte Minuten sind bestätigt, die übrige Verfügbarkeit ist offen."
			} else if listingState == "not_registered" {
				rep.Reason = "Serie nicht registriert. Gespeicherte Minuten sind bestätigt, die übrige Verfügbarkeit ist offen."
			}
		}
		ci.ExpectedSlots = rep.Expected
		ci.ObservedSlots = rep.Observed
		ci.Duplicates = rep.Duplicates
		ci.DenominatorOk = rep.DenominatorOK
		ci.Reason = rep.Reason
		if rep.Coverage != nil {
			ci.Coverage = *rep.Coverage
		}
		if len(rep.Gaps) > 0 {
			ci.Gaps = rep.Gaps
		}
		out.Items = append(out.Items, ci)
	}
	return out, nil
}

type CoverageResult struct {
	Items []CoverageInterval `json:"items"`
}
