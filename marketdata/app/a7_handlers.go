package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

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
		if symbol, discovered := s.Coverage.InstrumentSymbol(sid); !known && discovered && sid == "instr_spot_"+symbol {
			grid := domain.CheckSlots(r, r.Start, time.Time{}, times)
			rep.Observed, rep.Duplicates = grid.Observed, grid.Duplicates
			if grid.Expected > 0 && len(grid.Gaps) == 0 && grid.Observed == grid.Expected && grid.Duplicates == 0 {
				rep = grid
			} else {
				rep.Reason = "Listing-Datum fehlt. Gespeicherte Minuten sind bestätigt, die übrige Verfügbarkeit ist offen."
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

// handleMaintenanceGet reports local, redacted findings for a capability.
func (s *Service) handleMaintenanceGet(actor Actor, params map[string]any) (any, *domain.AppError) {
	capID := paramString(params, "capabilityId")
	if capID == "" {
		return nil, domain.InvalidInput("capabilityId", "required")
	}
	// Pinned inventory evidence lives in providers/bybit; app reads the
	// local maintenance reports without contacting any provider.
	reports := []MaintenanceReport{}
	if s.Maintenance != nil {
		var err error
		reports, err = s.Maintenance.MaintenanceReports(capID)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
	}
	return MaintenanceGetResult{CapabilityID: capID, Reports: reports}, nil
}

type MaintenanceGetResult struct {
	CapabilityID string              `json:"capabilityId"`
	Reports      []MaintenanceReport `json:"reports"`
}

// redactSecrets masks credential-like substrings before any persistence
// or echo (07/E7: no token, even inside a diagnostic description).
func redactSecrets(s string) string {
	re := regexp.MustCompile(`(?i)(bearer\s+|api[_-]?key\s*[=:]\s*|token\s*[=:]\s*)\S+`)
	return re.ReplaceAllString(s, "$1***REDACTED***")
}

func (s *Service) handleMaintenanceReport(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.Maintenance == nil {
		return nil, domain.Unavailable("maintenance_report (no maintenance store)")
	}
	idem := paramString(params, "idempotencyKey")
	rep := MaintenanceReport{
		ID: "mrep_" + PayloadHash("maintenance", actor.ID, idem), CapabilityID: paramString(params, "capabilityId"),
		EvidenceIDs: paramStringList(params, "evidenceIds"), Classification: paramString(params, "classification"),
		Description: redactSecrets(paramString(params, "description")), ActorID: actor.ID, IdempotencyKey: idem,
	}
	if err := s.Maintenance.SaveMaintenanceReport(rep); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			return nil, &domain.AppError{Code: domain.ErrKeyReuse, Message: "idempotency key reused with different payload"}
		}
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return rep, nil
}

func (s *Service) handleAuditList(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.Audit == nil {
		return nil, domain.Unavailable("audit_list (no audit log configured)")
	}
	f := AuditFilter{ActorID: paramString(params, "actorId"), OperationID: paramString(params, "operationId")}
	if r, err := paramRange(params); err == nil {
		f.Start, f.End = r.Start, r.End
	}
	f.Limit = int(paramInt(params, "limit"))
	if f.Limit == 0 {
		f.Limit = 25
	}
	if f.Limit > 100 {
		return nil, domain.InvalidInput("limit", "limit max 100")
	}
	if cur := paramString(params, "cursor"); cur != "" {
		c, err := decodeCursor(cur)
		if err != nil || c.Hash != cursorBinding(actor.ID, "audit", fmt.Sprint(f)) {
			return nil, domain.Forbidden("cursor not bound to this actor/filter")
		}
		f.Offset = c.Offset
	}
	entries, err := s.Audit.AuditList(f)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	res := AuditResult{Items: entries, TotalEligible: len(entries) + f.Offset}
	if len(entries) == f.Limit {
		res.NextCursor = encodeCursor(f.Offset+len(entries), cursorBinding(actor.ID, "audit", fmt.Sprint(f)))
	}
	return res, nil
}

type AuditResult struct {
	Items         []AuditEntry `json:"items"`
	TotalEligible int          `json:"totalEligible"`
	NextCursor    string       `json:"nextCursor,omitempty"`
}

// handleDeletePreview computes transitive children, pins and blocked
// units without deleting anything (02 deletion step 1, 09 R3).
func (s *Service) handleDeletePreview(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.DeletePlans == nil {
		return nil, domain.Unavailable("delete_preview (no delete journal configured)")
	}
	ids := paramStringList(params, "objectIds")
	if len(ids) == 0 || len(ids) > 100 {
		return nil, domain.InvalidInput("objectIds", "1-100 objectIds required")
	}
	expectedRaw, _ := params["expectedVersions"].([]any)
	if len(expectedRaw) != len(ids) {
		return nil, domain.InvalidInput("expectedVersions", "must match objectIds length")
	}
	expected := map[string]int{}
	for i, e := range expectedRaw {
		switch n := e.(type) {
		case float64:
			expected[ids[i]] = int(n)
		case int:
			expected[ids[i]] = n
		default:
			return nil, domain.InvalidInput("expectedVersions", "integer versions required")
		}
	}
	plan := DeletePlan{
		ID: domain.NewID("dplan"), ActorID: actor.ID, ObjectIDs: ids,
		ExpectedVers: expected, Children: []string{}, Pins: []string{}, Blocked: []string{},
		OperatorChannelRequired: true,
	}
	for _, id := range ids {
		kids, err := s.DeletePlans.ChildrenOf(id)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		plan.Children = append(plan.Children, kids...)
		// WHY PinsForObject: pins are held on logical snapshot IDs
		// (02), while delete_preview names object hashes; a pinned
		// snapshot makes all its manifest objects undeletable.
		pins, err := s.DeletePlans.PinsForObject(id)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		plan.Pins = append(plan.Pins, pins...)
		if len(kids) > 0 {
			plan.Blocked = append(plan.Blocked, id+":referenced-by-children")
		}
		if len(pins) > 0 {
			plan.Blocked = append(plan.Blocked, id+":pinned")
		}
		if expected[id] != 1 {
			plan.Blocked = append(plan.Blocked, id+":version-mismatch")
		}
		nbytes, err := s.DeletePlans.ObjectBytes(id)
		if err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
		plan.LogicalBytes += nbytes
		if len(plan.Blocked) == 0 {
			plan.Freeable += nbytes
		}
	}
	plan.ExpiresAt = s.Clock.Now().Add(5 * time.Minute) // 03: 5-min plan TTL
	plan.PlanHash = PayloadHash("delete_preview", plan.ID, canonicalJSON(plan.ObjectIDs), canonicalJSON(plan.ExpectedVers),
		fmt.Sprint(plan.Blocked), fmt.Sprint(plan.Pins), domain.FormatUTC(plan.ExpiresAt))
	if err := s.DeletePlans.SaveDeletePlan(plan); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	return plan, nil
}

// handleDeleteConfirm consumes a single-use operator approval bound to
// the exact plan hash, tombstones the catalog entry and journals the
// removal. WHY gated: 09 R3 forbids a data-channel actor issuing its
// own approval; without an independent operator check it stays locked.
func (s *Service) handleDeleteConfirm(actor Actor, params map[string]any) (any, *domain.AppError) {
	if s.DeletePlans == nil {
		return nil, domain.Unavailable("delete_confirm (no delete journal configured)")
	}
	if s.OperatorCheck == nil {
		return nil, domain.Unavailable("delete_confirm (independent operator channel not configured, 09 R3)")
	}
	planID := paramString(params, "planId")
	planHash := paramString(params, "planHash")
	approvalID := paramString(params, "approvalId")
	plan, found, err := s.DeletePlans.GetDeletePlan(planID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	if !found {
		return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "delete plan not found: " + planID}
	}
	if plan.ActorID != actor.ID {
		return nil, domain.Forbidden("delete plan belongs to another actor")
	}
	if plan.PlanHash != planHash {
		return nil, &domain.AppError{Code: domain.ErrStalePlan, Message: "delete plan hash mismatch"}
	}
	if s.Clock.Now().After(plan.ExpiresAt) {
		return nil, &domain.AppError{Code: domain.ErrExpired, Message: "delete plan expired"}
	}
	if !s.OperatorCheck(approvalID, planID, planHash, s.Clock.Now()) {
		return nil, domain.Forbidden("approval not issued by independent operator channel")
	}
	opID, err := s.DeletePlans.ConsumeApproval(approvalID, planID, planHash, actor.ID)
	if err != nil {
		return nil, &domain.AppError{Code: domain.ErrInvalidState, Message: err.Error()}
	}
	journalID := "del_" + domain.NewID("log")
	if err := s.DeletePlans.AppendDeleteJournal(journalID, planID, actor.ID, opID,
		string(mustJSON(plan.ObjectIDs)), "TOMBSTONED"); err != nil {
		return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	for _, id := range plan.ObjectIDs {
		if err := s.DeletePlans.TombstoneObject(id); err != nil {
			return nil, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
		}
	}
	return DeleteConfirmResult{JournalID: journalID, Tombstoned: len(plan.ObjectIDs), State: "TOMBSTONED"}, nil
}

type DeleteConfirmResult struct {
	JournalID  string `json:"journalId"`
	Tombstoned int    `json:"tombstoned"`
	State      string `json:"state"`
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
