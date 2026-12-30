package app

// WHY job creation and field-offering checks are separate from the load
// orchestration: both are deterministic contracts that keep IDs,
// provenance and validation reasons in one place (plan §§3/4).

import (
	"strings"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// offeredFields returns the product's logical field names for the bound
// capability. WHY adapter catalog instead of a global DEFAULT_FIELDS:
// a product without turnover must not offer it, and special fields must
// appear (plan §3).
func (s *Service) offeredFields(providerID, capabilityID string) ([]string, string) {
	var raw []FieldInfo
	if s.Providers != nil {
		adapter, _, err := s.Providers.Resolve(providerID, capabilityID)
		if err != nil {
			return nil, err.Error()
		}
		raw = adapter.FieldCatalog(capabilityID)
	} else if s.Provider != nil {
		raw = s.Provider.FieldCatalog()
	} else {
		return nil, "kein Feldkatalog konfiguriert"
	}
	out := make([]string, 0, len(raw))
	for _, f := range raw {
		name := logicalFieldName(f.FieldID)
		if name != "" && !containsString(out, name) {
			out = append(out, name)
		}
	}
	return out, ""
}

func logicalFieldName(fieldID string) string {
	if i := strings.LastIndex(fieldID, "/"); i >= 0 {
		return fieldID[i+1:]
	}
	return fieldID
}

func containsString(items []string, v string) bool {
	for _, s := range items {
		if s == v {
			return true
		}
	}
	return false
}

func (s *Service) defaultProfileFields(providerID, capabilityID string) []string {
	offered, reason := s.offeredFields(providerID, capabilityID)
	if reason != "" {
		return []string{"openTime", "seriesId"}
	}
	return append([]string{"openTime", "seriesId"}, offered...)
}

// checkOfferedFields refuses unknown/unsupported fields visibly instead
// of silently omitting them on write (plan §3).
func (s *Service) checkOfferedFields(target ProfileTarget, fields []string) string {
	offered, reason := s.offeredFields(target.ProviderID, target.CapabilityID)
	if reason != "" {
		return reason
	}
	for _, f := range fields {
		if f == "openTime" || f == "seriesId" {
			continue
		}
		if !containsString(offered, f) {
			return "Feld " + f + " wird von " + target.ProviderID + " / " + target.CapabilityID + " nicht angeboten"
		}
		rule, ok := ProfileFieldRuleFor(target.Profile, f)
		if !ok || !rule.Storable {
			return rule.Reason
		}
	}
	return ""
}

// finishProfileLoadJob persists one terminal job as the single progress
// and result handle for the two load actions. WHY payload carries the
// target key and publication hash: the infocard binds its progress and
// post-load refresh strictly to the started target (§4.4).
func (s *Service) finishProfileLoadJob(actor Actor, target ProfileTarget, strategy, idem,
	hash string, rows int, gaps []domain.Range, state, msg string,
) (Job, *domain.AppError) {
	job := Job{
		ID: domain.NewID("job"), ActorID: actor.ID, Kind: "profile_load",
		State: JobQueued, Version: 1, ProviderID: target.ProviderID,
		Payload: map[string]any{
			"targetKey": target.Key(), "profile": target.Profile,
			"strategy": strategy, "seriesId": target.SeriesID,
			"artifactHash": hash, "rows": rows,
			"openGaps": gaps, "message": msg,
		},
	}
	created, existing, err := s.Jobs.CreateJobIdempotent(job, "profile_load", idem,
		PayloadHash("profile_load", target.Key(), strategy, idem))
	if err != nil {
		return Job{}, &domain.AppError{Code: domain.ErrStorageBlocked, Message: err.Error(), Retryable: true}
	}
	// WHY idempotente Wiederholung: ein bereits terminaler Job darf nicht
	// erneut in Running überführt werden; der gespeicherte Zustand ist die
	// einzige wahre Antwort auf denselben (actor, op, key)-Aufruf (§4.4).
	if existing && JobTerminal(created.State) {
		return created, nil
	}
	cur, terr := s.Jobs.TransitionJob(created.ID, created.Version, JobRunning)
	if terr != nil {
		return Job{}, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	fin, terr := s.Jobs.TransitionJob(cur.ID, cur.Version, state)
	if terr != nil {
		return Job{}, &domain.AppError{Code: domain.ErrInvalidState, Message: terr.Error()}
	}
	fin.Payload = job.Payload
	return fin, nil
}
