package app

import (
	"io"
	"sync"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Service is the minimal A1 dispatch layer over the registry.
// WHY fail-closed: unknown operations and missing rights are rejected
// before any handler runs; unimplemented operations answer UNAVAILABLE
// without side effects (03/09). A2-A6 add handlers behind this same gate.
type Service struct {
	Registry     *Registry
	Clock        Clock
	Generation   int64
	NewRequestID func() string
	Catalog      CatalogPort  // optional A2 read port; nil fails catalog ops closed
	Provider     ProviderPort // optional A3 provider port; nil fails provider ops closed
	// Providers ist die Provider-Registry (P1); gesetzt ⇒ Routing und
	// capabilities_list laufen über Deskriptoren/Inventar. Nil ⇒
	// Legacy-Verhalten (ProviderPort + Operationsliste) für Bestand/Tests.
	Providers     *ProviderRegistry
	Jobs          JobStore     // optional A4 persistence; nil fails job ops closed
	Coverage      CoveragePort // planner evidence source (A4)
	Worker        *Worker      // optional A4 execution engine
	Snapshot      SnapshotPort // optional A5 snapshot reads
	Artifacts     ArtifactStore
	ExportPlans   ExportPlanStore
	// ProfileStock ist der dauerhafte Ziel→Artefakt-Index der
	// Instrumentkarte (infokarte-profilbestand §1). Nil ⇒ stock/load
	// fail-closed, kein stiller Fallback auf den Parquet-Katalog.
	ProfileStock  ProfileStockPort
	CuratePlans   CuratePlanStore // optional A6; nil fails curate ops closed
	Recipes       RecipeStore     // optional A6; nil fails recipe ops closed
	ParquetWriter func(w io.Writer, bars []domain.Bar) error
	// MLWriter writes ML examples as Parquet (A6); nil disables ml mode.
	MLWriter      func(w io.Writer, examples []compute.MLExample) error
	Audit         AuditPort                                                     // append-only audit; nil refuses mutating ops (task 06), reads stay available
	DeletePlans   DeletePlanPort                                                // optional A7; nil fails delete ops closed
	Maintenance   MaintenancePort                                               // optional A7; nil fails maintenance_report closed
	OperatorCheck func(operatorID, planID, planHash string, now time.Time) bool // 09 R3: independent operator channel
	// WHY Doppelstart-Sperre je Ziel: zwei parallele Ladeaktionen für
	// denselben TargetKey/Zeitraum würden denselben Bestand konkurrierend
	// veröffentlichen (plan §4.4).
	profileLoadMu sync.Mutex
	profileLoads  map[string]bool
}

func NewService(clock Clock) *Service {
	return &Service{
		Registry:     NewRegistry(operationCatalog()),
		Clock:        clock,
		NewRequestID: func() string { return domain.NewID("req") },
	}
}

// CapabilitiesResult is the A1 capabilities_list payload: every registered
// operation with its personalised availability. WHY per-actor filtering:
// an actor without the right must not learn handler internals beyond the
// public catalog contract; disabledReason carries the distinction (03).
type CapabilitiesResult struct {
	Items []CapabilityItem `json:"items"`
}

type CapabilityItem struct {
	OperationID    string `json:"operationId"`
	Right          string `json:"right"`
	Package        string `json:"package"`
	Implemented    bool   `json:"implemented"`
	DisabledReason string `json:"disabledReason,omitempty"`
	Status         string `json:"status"` // implemented|unavailable
}

// mutatingOps are the operations whose handlers persist state (plans,
// jobs, artifacts, reports, deletions). WHY an explicit set instead of
// a right heuristic: several *_preview handlers persist plans, while
// some non-read rights (sample) are pure reads — the set must match
// actual handler side effects, verified per handler.
var mutatingOps = map[string]bool{
	"discovery_refresh": true, "availability_probe": true,
	"fetch_plan": true, "fetch_start": true,
	"job_pause": true, "job_resume": true, "job_cancel": true,
	"curate_preview": true, "curate_start": true,
	"export_preview": true, "export_start": true,
	"profile_load": true,
	"delete_preview": true, "delete_confirm": true,
	"recipe_preview": true, "recipe_save": true, "recipe_run": true,
	"maintenance_report": true,
}

// Dispatch executes one request through: lookup -> schema -> rights ->
// handler. The request ID is always server-generated when absent.
// Dispatch records an append-only audit entry for every request after
// the gate decision (07/E7). WHY wrapper: no handler can bypass audit
// on an early return; request params are never persisted.
//
// Audit contract (task 06): a mutating operation is refused before its
// handler runs when no audit path is configured, so a mutation without
// an audit trail cannot happen through this service. Mutation and
// audit append are two separate writes (the storage ports expose no
// shared transaction), so they are journalized rather than atomic: if
// the append fails after dispatch, the caller receives a visible
// UNAVAILABLE error instead of a silent success — the mutation is
// flagged, never hidden.
func (s *Service) Dispatch(req Request) (Envelope, *domain.AppError) {
	env, aerr := s.dispatchInner(req)
	if s.Audit != nil {
		op := ""
		right := ""
		if o, ok := s.Registry.Get(req.OperationID); ok {
			op, right = o.ID, o.Right
		}
		outcome, code := "OK", ""
		if aerr != nil {
			outcome, code = "FAIL", string(aerr.Code)
		}
		if err := s.Audit.AppendAudit(AuditEntry{
			Timestamp: env.Timestamp, RequestID: env.RequestID, ActorID: req.Actor.ID,
			OperationID: op, Outcome: outcome, ErrorCode: code, Right: right,
		}); err != nil {
			auditErr := &domain.AppError{Code: domain.ErrUnavailable,
				Message: "audit persistence failed: " + err.Error(), RequestID: env.RequestID}
			if aerr == nil {
				// WHY fail the response: reporting success while the
				// audit entry is missing would fabricate a trail.
				return env, auditErr
			}
			// Keep the original fachlicher Fehler; the audit failure is
			// appended so both remain visible to the caller.
			aerr.Message += "; audit persistence failed: " + err.Error()
		}
	}
	return env, aerr
}

func (s *Service) dispatchInner(req Request) (Envelope, *domain.AppError) {
	reqID := req.RequestID
	if reqID == "" {
		reqID = s.NewRequestID()
	}
	env := Envelope{
		RequestID:       reqID,
		ContractVersion: ContractVersion,
		Timestamp:       domain.FormatUTC(s.Clock.Now()),
		Generation:      s.Generation,
	}
	op, ok := s.Registry.Get(req.OperationID)
	if !ok {
		return env, withReqID(domain.InvalidInput("operationId", "unknown operation: "+req.OperationID), reqID)
	}
	if err := s.Registry.ValidateParams(op, req.Params); err != nil {
		if ae, isAE := err.(*domain.AppError); isAE {
			return env, withReqID(ae, reqID)
		}
		return env, withReqID(domain.InvalidInput("params", err.Error()), reqID)
	}
	if req.Actor.ID == "" {
		return env, withReqID(&domain.AppError{Code: domain.ErrUnauthenticated, Message: "no authenticated actor"}, reqID)
	}
	if !req.Actor.HasRight(op.Right) {
		return env, withReqID(domain.Forbidden("actor lacks right "+op.Right+" for "+op.ID), reqID)
	}
	if !op.Implemented {
		return env, withReqID(domain.Unavailable(op.ID), reqID)
	}
	if mutatingOps[op.ID] && s.Audit == nil {
		// WHY fail closed before the handler: without an audit path the
		// mutation would leave no Nachweis; refusing here is the only
		// point where prevention is still possible (task 06).
		return env, withReqID(&domain.AppError{Code: domain.ErrUnavailable,
			Message: "audit log required for mutating operation " + op.ID}, reqID)
	}
	switch op.ID {
	case "quality_get":
		res, aerr := s.handleQuality(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "sample_get":
		res, aerr := s.handleSample(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "profile_get":
		// WHY same handler: 03 gives quality/profile one row contract;
		// profile adds the distribution/returns metrics of the shared
		// registry (04), quality stays available on the same metrics.
		res, aerr := s.handleQuality(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "compare_get":
		res, aerr := s.handleCompare(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "chart_get":
		res, aerr := s.handleChart(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "indicator_get":
		res, aerr := s.handleIndicator(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "curate_preview":
		res, aerr := s.handleCuratePreview(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "curate_start":
		res, aerr := s.handleCurateStart(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "recipe_preview":
		res, aerr := s.handleRecipePreview(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "recipe_save":
		res, aerr := s.handleRecipeSave(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "recipe_get":
		res, aerr := s.handleRecipeGet(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "recipe_run":
		res, aerr := s.handleRecipeRun(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	case "recipe_result_get":
		res, aerr := s.handleRecipeResultGet(req.Actor, req.Params)
		if aerr != nil {
			return env, withReqID(aerr, reqID)
		}
		env.Result = res
		return env, nil
	}
	if handled, out, aerr := s.dispatchA7(env, reqID, op, req.Actor, req.Params); handled {
		return out, aerr
	}
	return env, withReqID(domain.Unavailable(op.ID), reqID)
}

func withReqID(e *domain.AppError, reqID string) *domain.AppError {
	e.RequestID = reqID
	return e
}

func (s *Service) capabilities(actor Actor) CapabilitiesResult {
	items := make([]CapabilityItem, 0, len(s.Registry.Order))
	for _, op := range s.Registry.All() {
		item := CapabilityItem{
			OperationID: op.ID,
			Right:       op.Right,
			Package:     op.Package,
			Implemented: op.Implemented,
		}
		switch {
		case !actor.HasRight(op.Right):
			item.Status = "unavailable"
			item.DisabledReason = "missing right: " + op.Right
		case !op.Implemented:
			item.Status = "unavailable"
			item.DisabledReason = "not yet implemented (package " + op.Package + ")"
		default:
			item.Status = "implemented"
		}
		items = append(items, item)
	}
	return CapabilitiesResult{Items: items}
}
