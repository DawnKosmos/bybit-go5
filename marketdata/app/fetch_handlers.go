package app

import (
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func paramString(params map[string]any, name string) string {
	s, _ := params[name].(string)
	return s
}

func paramInt(params map[string]any, name string) int64 {
	switch v := params[name].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func paramStringList(params map[string]any, name string) []string {
	arr, _ := params[name].([]any)
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func paramRange(params map[string]any) (domain.Range, *domain.AppError) {
	obj, _ := params["range"].(map[string]any)
	if obj == nil {
		return domain.Range{}, domain.InvalidInput("range", "range object required")
	}
	start, err1 := domain.ParseUTC(paramString(obj, "start"))
	end, err2 := domain.ParseUTC(paramString(obj, "end"))
	if err1 != nil || err2 != nil {
		return domain.Range{}, domain.InvalidInput("range", "range start/end must be UTC RFC3339")
	}
	r := domain.Range{Start: start, End: end}
	if err := r.Validate(); err != nil {
		return domain.Range{}, err.(*domain.AppError)
	}
	return r, nil
}

func paramBudget(params map[string]any) Budget {
	obj, _ := params["budget"].(map[string]any)
	if obj == nil {
		return Budget{}
	}
	return Budget{
		MaxRequests:   paramInt(obj, "maxRequests"),
		MaxBytes:      paramInt(obj, "maxBytes"),
		MaxDurationMs: paramInt(obj, "maxDurationMs"),
	}
}

func (s *Service) jobsReady(op Operation) *domain.AppError {
	if s.Jobs == nil {
		return domain.Unavailable(op.ID + " (no job store configured)")
	}
	return nil
}

func (s *Service) handleFetchPlan(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "fetch_plan"}); err != nil {
		return nil, err
	}
	if s.Coverage == nil {
		return nil, domain.Unavailable("fetch_plan (no coverage evidence configured)")
	}
	r, aerr := paramRange(params)
	if aerr != nil {
		return nil, aerr
	}
	planner := Planner{Coverage: s.Coverage, Clock: s.Clock, Providers: s.Providers}
	plan, aerr := planner.MakePlan(actor, PlanInput{
		SeriesIDs:        paramStringList(params, "seriesIds"),
		ProviderID:       paramString(params, "providerId"),
		CapabilityID:     paramString(params, "capabilityId"),
		Range:            r,
		DiscoveryVersion: paramString(params, "discoveryVersion"),
		SnapshotID:       paramString(params, "snapshotId"),
		Mode:             paramString(params, "mode"),
		Budget:           paramBudget(params),
		Reason:           paramString(params, "reason"),
	})
	if aerr != nil {
		return nil, aerr
	}
	if err := s.Jobs.SavePlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return plan, nil
}

func (s *Service) handleFetchStart(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "fetch_start"}); err != nil {
		return nil, err
	}
	planID := paramString(params, "planId")
	planHash := paramString(params, "planHash")
	idem := paramString(params, "idempotencyKey")
	plan, found, err := s.Jobs.GetPlan(planID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "plan not found: " + planID}
	}
	if plan.ActorID != actor.ID {
		return nil, domain.Forbidden("plan belongs to another actor")
	}
	if plan.Hash != planHash {
		return nil, &domain.AppError{Code: domain.ErrStalePlan, Message: "plan hash mismatch (plan changed; re-plan required)"}
	}
	if s.Clock.Now().After(plan.ExpiresAt) {
		return nil, &domain.AppError{Code: domain.ErrExpired, Message: "plan expired"}
	}
	if !plan.Feasible {
		return nil, &domain.AppError{Code: domain.ErrLimit, Message: "plan forecast exceeds hard budget (split the range)"}
	}
	// WHY Provider aus dem Plan (Plan §4.5): fetch_start routet aus der
	// verifizierten Planbindung, nie aus einem Literal. Alte gespeicherte
	// Pläne ohne Bindung fallen auf den dokumentierten Legacy-Default.
	planProvider := "bybit"
	if len(plan.Series) > 0 && plan.Series[0].ProviderID != "" {
		planProvider = plan.Series[0].ProviderID
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "fetch", State: JobQueued, Version: 1,
		PlanID: plan.ID, BudgetRequests: plan.Budget.MaxRequests, BudgetBytes: plan.Budget.MaxBytes,
		ProviderID: planProvider, Payload: map[string]any{"planId": plan.ID, "mode": plan.Mode},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "fetch_start", idem, PayloadHash("fetch_start", planID, planHash))
	if err != nil {
		if strings.HasPrefix(err.Error(), "KEY_REUSE") {
			return nil, &domain.AppError{Code: domain.ErrKeyReuse, Message: "idempotency key reused with different payload"}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !existing && s.Worker != nil {
		s.Worker.Start(created.ID)
		created, _, _ = s.Jobs.GetJob(created.ID)
	}
	return created, nil
}

func (s *Service) handleJobsList(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "jobs_list"}); err != nil {
		return nil, err
	}
	all, err := s.Jobs.ListJobs(paramString(params, "state"), paramString(params, "providerId"))
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	items := make([]Job, 0, len(all))
	for _, j := range all {
		if j.ActorID == actor.ID {
			items = append(items, j)
		}
	}
	return map[string]any{"items": items}, nil
}

func (s *Service) ownJob(actor Actor, jobID string) (Job, *domain.AppError) {
	job, found, err := s.Jobs.GetJob(jobID)
	if err != nil {
		return job, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return job, &domain.AppError{Code: domain.ErrNotFound, Message: "job not found: " + jobID}
	}
	if job.ActorID != actor.ID {
		return job, domain.Forbidden("job belongs to another actor")
	}
	return job, nil
}

func (s *Service) handleJobGet(actor Actor, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(Operation{ID: "job_get"}); err != nil {
		return nil, err
	}
	job, aerr := s.ownJob(actor, paramString(params, "jobId"))
	if aerr != nil {
		return nil, aerr
	}
	return job, nil
}

func (s *Service) handleJobControl(actor Actor, op Operation, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(op); err != nil {
		return nil, err
	}
	job, aerr := s.ownJob(actor, paramString(params, "jobId"))
	if aerr != nil {
		return nil, aerr
	}
	// Control right is registry-gated; additionally the original
	// execution right is required (03 job_pause/resume/cancel).
	execRight := "fetch"
	if job.Kind == "probe" || job.Kind == "discovery" {
		execRight = "probe"
	}
	if !actor.HasRight(execRight) {
		return nil, domain.Forbidden("actor lacks original execution right " + execRight)
	}
	expected := paramInt(params, "expectedVersion")
	transition := func(to string) (Job, *domain.AppError) {
		nj, err := s.Jobs.TransitionJob(job.ID, expected, to)
		if err != nil {
			return nj, &domain.AppError{Code: domain.ErrInvalidState, Message: err.Error()}
		}
		return nj, nil
	}
	switch op.ID {
	case "job_pause":
		nj, aerr := transition(JobPausing)
		if aerr != nil {
			return nil, aerr
		}
		if nj.State == JobPausing && (job.State == JobQueued) {
			var terr error
			nj, terr = s.Jobs.TransitionJob(nj.ID, nj.Version, JobPaused)
			if terr != nil {
				return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
			}
			_ = s.Jobs.ReleaseReservations(nj.ID)
		}
		return nj, nil
	case "job_resume":
		nj, aerr := transition(JobQueued)
		if aerr != nil {
			return nil, aerr
		}
		if s.Worker != nil {
			s.Worker.Start(nj.ID)
			nj, _, _ = s.Jobs.GetJob(nj.ID)
		}
		return nj, nil
	case "job_cancel":
		nj, aerr := transition(JobCancelling)
		if aerr != nil {
			return nil, aerr
		}
		if job.State == JobQueued || job.State == JobPaused {
			nnj, err := s.Jobs.TransitionJob(nj.ID, nj.Version, JobCancelled)
			if err != nil {
				return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: err.Error()}
			}
			_ = s.Jobs.ReleaseReservations(nnj.ID)
			return nnj, nil
		}
		return nj, nil
	}
	return nil, domain.Unavailable(op.ID)
}

func (s *Service) handleProbeStart(actor Actor, op Operation, params map[string]any) (any, *domain.AppError) {
	if err := s.jobsReady(op); err != nil {
		return nil, err
	}
	idem := paramString(params, "idempotencyKey")
	budget := paramBudget(params)
	// WHY Provider aus Params/Bindung (Plan §4.5): discovery trägt den
	// angeforderten Provider, probe die Bindung seiner Serie — kein Literal.
	probeProvider := paramString(params, "providerId")
	if probeProvider == "" {
		if sid := paramString(params, "seriesId"); sid != "" {
			probeProvider = s.derivedJobProvider([]string{sid})
		} else {
			probeProvider = "bybit"
		}
	}
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, State: JobQueued, Version: 1,
		BudgetRequests: budget.MaxRequests, BudgetBytes: budget.MaxBytes, ProviderID: probeProvider,
	}
	var payloadHash string
	switch op.ID {
	case "discovery_refresh":
		job.Kind = "discovery"
		job.Payload = map[string]any{"providerId": paramString(params, "providerId")}
		payloadHash = PayloadHash(op.ID, paramString(params, "providerId"))
	case "availability_probe":
		job.Kind = "probe"
		r, aerr := paramRange(params)
		if aerr != nil {
			return nil, aerr
		}
		job.Payload = map[string]any{
			"seriesId": paramString(params, "instrumentId"), "symbol": paramString(params, "instrumentId"),
			"start": domain.FormatUTC(r.Start), "capabilityId": paramString(params, "capabilityId"),
		}
		payloadHash = PayloadHash(op.ID, paramString(params, "instrumentId"), domain.FormatUTC(r.Start))
	default:
		return nil, domain.Unavailable(op.ID)
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, op.ID, idem, payloadHash)
	if err != nil {
		if strings.HasPrefix(err.Error(), "KEY_REUSE") {
			return nil, &domain.AppError{Code: domain.ErrKeyReuse, Message: "idempotency key reused with different payload"}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !existing && s.Worker != nil {
		s.Worker.Start(created.ID)
		created, _, _ = s.Jobs.GetJob(created.ID)
	}
	return created, nil
}
