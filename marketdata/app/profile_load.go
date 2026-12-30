package app

// WHY both infocard load actions share this single operation: only the
// strategy differs (missing vs. full); target binding, validation,
// provider fetch, merge, atomic publication and job reporting are one
// path (plan infokarte-profilbestand §4).

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func (s *Service) handleProfileLoad(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.ProfileStock == nil || s.Jobs == nil || s.Artifacts == nil {
		return nil, domain.Unavailable("profile_load (profile publication store not configured)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	strategy := paramString(params, "strategy")
	// WHY idem ist schema-pflichtig: die Aufruferseite erzeugt je Klick
	// einen frischen Key, damit jede Aktion einen eigenen Job erhält;
	// eine Wiederholung desselben Keys liefert den terminalen Job zurück.
	idem := paramString(params, "idempotencyKey")
	fields := paramStringList(params, "fieldIds")
	if len(fields) == 0 {
		fields = s.defaultProfileFields(paramString(params, "providerId"), paramString(params, "capabilityId"))
	}
	target, reason := s.ResolveProfileTarget(ProfileTargetParams{
		SeriesID: paramString(params, "seriesId"),
		ProviderID: paramString(params, "providerId"),
		CapabilityID: paramString(params, "capabilityId"),
		Profile: paramString(params, "profile"),
		ProfileParams: paramString(params, "profileParams"),
		FieldIDs: fields,
	})
	if reason != "" {
		return nil, domain.InvalidInput("profile", reason)
	}
	if err := s.checkOfferedFields(target, fields); err != "" {
		return nil, domain.InvalidInput("fieldIds", err)
	}
	// WHY keine selbst gesetzte Obergrenze: der Worker publiziert und
	// checkpointet jede Provider-Seite einzeln im Parquet-Katalog; nach
	// Abbruch oder Crash liest profile_load den Katalog und holt nur die
	// verbleibenden Daten (§4). Eine künstliche Budgetschranke würde dem
	// Nutzer unnötige manuelle Zeitraumzerlegung aufbürden.
	lockKey := target.Key() + "|" + domain.FormatUTC(r.Start) + "|" + domain.FormatUTC(r.End) + "|" + strategy
	s.profileLoadMu.Lock()
	if s.profileLoads == nil {
		s.profileLoads = map[string]bool{}
	}
	if s.profileLoads[lockKey] {
		s.profileLoadMu.Unlock()
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: "Für dieses Ziel läuft bereits ein Ladeauftrag"}
	}
	s.profileLoads[lockKey] = true
	s.profileLoadMu.Unlock()
	defer func() {
		s.profileLoadMu.Lock()
		delete(s.profileLoads, lockKey)
		s.profileLoadMu.Unlock()
	}()

	stock, _ := s.computeProfileStock(target, r)
	if stock.Status == "unavailable" {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: stock.Reason, Retryable: true}
	}
	current, _, _, _, readReason := s.targetRows(target, r)
	if readReason != "" {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: readReason, Retryable: true}
	}
	work, workReason := s.profileWorkRanges(target, r, strategy, stock, current)
	if workReason != "" {
		return nil, domain.InvalidInput("strategy", workReason)
	}
	// WHY Re-Validierung des Ziels vor dem Provider-Abruf: wechselt der
	// Zielstand zwischen Lesen und Start, wird der Abruf verworfen statt
	// auf einen veralteten Bestand zu publizieren (§4.3).
	fetchJob, fetchErr := s.runProfileFetch(actor, target, r, work, strategy, idem)
	if fetchErr != nil {
		return nil, fetchErr
	}
	if fetchJob.State == JobFailed || fetchJob.State == JobCancelled {
		return s.finishProfileLoadJob(actor, target, strategy, idem, "", 0,
			[]domain.Range{}, fetchJob.State, fetchJob.Error)
	}
	catRows, _, catErr := s.parquetCatalogRows(target.SeriesID, r)
	if catErr != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: catErr.Error(), Retryable: true}
	}
	composed := composeProfileRows(target, r, strategy, current, catRows)
	data, renderErr := s.renderProfileArtifact(target, composed)
	if renderErr != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: renderErr.Error()}
	}
	hash, putErr := s.Artifacts.PutBytes(data)
	if putErr != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: putErr.Error(), Retryable: true}
	}
	back, getErr := s.Artifacts.GetBytes(hash)
	sum := sha256.Sum256(back)
	if getErr != nil || hex.EncodeToString(sum[:]) != hash {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "publiziertes Artefakt nicht bestätigt"}
	}
	pub := ProfilePublication{
		PubID: "ppub_" + domain.NewID("pub"), TargetKey: target.Key(),
		ProviderID: target.ProviderID, CapabilityID: target.CapabilityID,
		SeriesID: target.SeriesID, Interval: target.Interval, Profile: target.Profile,
		Params: target.ProfileParams, FieldSchema: target.FieldSchema,
		Range: r, ArtifactHash: hash, Rows: len(composed),
		CreatedAt: domain.FormatUTC(s.Clock.Now()),
	}
	if err := s.ProfileStock.SaveProfilePublication(pub); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	// WHY offene Lücken ausweisen: eine Teilantwort oder ein Abbruch darf
	// nie als vollständiger Erfolg erscheinen, auch wenn geprüfte Werte
	// sicher veröffentlicht wurden (§4.3).
	openGaps := []domain.Range{}
	if fetchJob.State == JobPartial {
		_, _, _, _, afterReason := s.targetRows(target, r)
		if afterReason == "" {
			after, _ := s.computeProfileStock(target, r)
			openGaps = after.Gaps
		}
	}
	state := JobSucceeded
	if len(openGaps) > 0 || fetchJob.State == JobPartial {
		state = JobPartial
	}
	msg := ""
	if state == JobPartial {
		msg = fmt.Sprintf("Provider-Antwort unvollständig; %d offene Lücke(n) im Ziel", len(openGaps))
	}
	return s.finishProfileLoadJob(actor, target, strategy, idem, hash, len(composed), openGaps, state, msg)
}

// profileWorkRanges computes the exact provider work for the strategy.
// WHY existing suitable raw data first: bar catalog rows already cover
// many missing target field values, so only genuinely unavailable
// minutes hit the provider (§4.1).
func (s *Service) profileWorkRanges(target ProfileTarget, r domain.Range, strategy string,
	stock ProfileStockResult, current []ProfileRow,
) ([]domain.Range, string) {
	if strategy == "full" {
		return []domain.Range{r}, ""
	}
	if strategy != "missing" {
		return nil, "unbekannte Strategie: " + strategy
	}
	bound := false
	if p := (&Planner{Coverage: s.Coverage, Providers: s.Providers}); p.boundSpotCapability(target.ProviderID, target.CapabilityID) {
		bound = true
	}
	if !stock.Denominator {
		if stock.ListingState != string(ListingMissing) || !bound {
			return nil, "Sollmenge unbekannt: " + stock.Reason
		}
	}
	var work []domain.Range
	if stock.Denominator {
		work = append(work, stock.Gaps...)
	} else {
		work = append(work, r) // begrenzter Backfill für bestätigte Spot-Zuordnung
	}
	catalog, _, cerr := s.parquetCatalogRows(target.SeriesID, r)
	if cerr != nil {
		return nil, "Parquet-Katalog nicht lesbar: " + cerr.Error()
	}
	byKey := map[string]ProfileRow{}
	for _, row := range catalog {
		byKey[row.key()] = row
	}
	selected := selectedValueFields(target)
	for _, row := range current {
		reusable := byKey[row.key()]
		for _, f := range selected {
			if row.Presence[f] == domain.Present {
				continue
			}
			if reusable.Presence[f] == domain.Present {
				continue // geeignete Rohdaten vorhanden, kein Provider-Abruf
			}
			end, err := domain.AddInterval(row.OpenTime, domain.Interval(target.Interval))
			if err == nil {
				work = append(work, domain.Range{Start: row.OpenTime, End: end})
			}
		}
	}
	return coalesceRanges(work), ""
}

func coalesceRanges(in []domain.Range) []domain.Range {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool { return in[i].Start.Before(in[j].Start) })
	out := []domain.Range{in[0]}
	for _, r := range in[1:] {
		last := &out[len(out)-1]
		if !r.Start.After(last.End) {
			if r.End.After(last.End) {
				last.End = r.End
			}
			continue
		}
		out = append(out, r)
	}
	return out
}
