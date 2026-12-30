package app

// WHY der Provider-Abruf für Profilladeaktionen ist eine eigene
// Verantwortung: er übernimmt die Ziel-Lücken in einen regulären
// fetch_plan/fetch_start-Job (Retry, Budget, Reservierung, Worker)
// und wird von profile_load aufgerufen (Modularisieren statt kürzen,
// coding-best-practice §1: der Block wandert wortgleich, nur die
// Datei und die Importe ändern sich).

import (
	"context"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

type targetCoverage struct {
	Coverage CoveragePort
	times    []time.Time
}

func (t targetCoverage) FinalBarTimes(seriesID string, r domain.Range) ([]time.Time, error) {
	out := make([]time.Time, 0, len(t.times))
	for _, ts := range t.times {
		if !ts.Before(r.Start) && ts.Before(r.End) {
			out = append(out, ts)
		}
	}
	return out, nil
}
func (t targetCoverage) ListingStart(seriesID string) (time.Time, bool) {
	return t.Coverage.ListingStart(seriesID)
}
func (t targetCoverage) InstrumentSymbol(seriesID string) (string, bool) {
	return t.Coverage.InstrumentSymbol(seriesID)
}
func (t targetCoverage) InstrumentBinding(seriesID string) (string, string, bool) {
	if bp, ok := t.Coverage.(InstrumentBindingPort); ok {
		return bp.InstrumentBinding(seriesID)
	}
	return "", "", false
}

func (s *Service) runProfileFetch(actor Actor, target ProfileTarget, r domain.Range, work []domain.Range,
	strategy string, budget Budget, idem string, stock ProfileStockResult,
) (Job, *domain.AppError) {
	if len(work) == 0 {
		return Job{State: JobSucceeded}, nil
	}
	if s.Worker == nil || s.Coverage == nil {
		return Job{}, domain.Unavailable("profile_load (provider fetch not configured)")
	}
	current, _, _, _, _ := s.targetRows(target, r)
	times := make([]time.Time, 0, len(current))
	for _, row := range current {
		times = append(times, row.OpenTime)
	}
	planner := Planner{Coverage: targetCoverage{Coverage: s.Coverage, times: times}, Clock: s.Clock, Providers: s.Providers}
	plan, aerr := planner.MakePlan(actor, PlanInput{
		SeriesIDs: []string{target.SeriesID}, ProviderID: target.ProviderID,
		CapabilityID: target.CapabilityID, Range: r,
		DiscoveryVersion: "local", Mode: "history",
		Budget: budget, Reason: "",
	})
	if aerr != nil {
		return Job{}, aerr
	}
	// WHY plan.Series[0].Fetch auf die Ziel-Lücken binden: MakePlan
	// liefert die Registry-Bindung und Budgetprüfung, der Abruf gilt aber
	// exakt dem gewählten Profilziel (und nicht dem Parquet-Katalog).
	sp := &plan.Series[0]
	sp.Fetch = work
	plan.EstRequests, plan.EstRows = 0, 0
	for _, fr := range work {
		m := int64(fr.End.Sub(fr.Start) / time.Minute)
		plan.EstRows += m
		plan.EstRequests += (m + PageMinutes - 1) / PageMinutes
	}
	plan.EstBytes = plan.EstRows * EstimatedBytesPerRow
	plan.Feasible = plan.EstRequests <= budget.MaxRequests && plan.EstBytes <= budget.MaxBytes
	if !plan.Feasible {
		return Job{}, &domain.AppError{Code: domain.ErrLimit, Message: "Abruf überschreitet das Budget — Zeitraum aufteilen"}
	}
	plan.Hash = planHash(plan)
	if err := s.Jobs.SavePlan(plan); err != nil {
		return Job{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "fetch", State: JobQueued, Version: 1,
		PlanID: plan.ID, BudgetRequests: budget.MaxRequests, BudgetBytes: budget.MaxBytes,
		ProviderID: target.ProviderID,
		Payload: map[string]any{"planId": plan.ID, "mode": "history", "profileLoad": target.Key()},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "profile_load_fetch",
		idem+"_fetch", PayloadHash("profile_load_fetch", target.Key(), domain.FormatUTC(r.Start), domain.FormatUTC(r.End), strategy))
	if err != nil {
		return Job{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if existing {
		cur, _, gerr := s.Jobs.GetJob(created.ID)
		if gerr == nil {
			created = cur
		}
		return created, nil
	}
	if err := s.Worker.RunJob(context.Background(), created.ID); err != nil {
		return Job{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: "Abrufjob fehlgeschlagen: " + err.Error(), Retryable: true}
	}
	final, _, _ := s.Jobs.GetJob(created.ID)
	return final, nil
}
