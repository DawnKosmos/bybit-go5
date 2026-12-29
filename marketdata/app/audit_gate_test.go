package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// Task 06 regression cover: mutations without an audit path are refused
// before the handler runs; audit persistence failures are visible.

type failingAudit struct{}

func (failingAudit) AppendAudit(app.AuditEntry) error {
	return errors.New("simulated audit disk failure")
}
func (failingAudit) AuditList(app.AuditFilter) ([]app.AuditEntry, error) {
	return nil, errors.New("simulated audit disk failure")
}

func TestMutatingOpWithoutAuditIsRefused(t *testing.T) {
	r := newRig(t)
	r.svc.Audit = nil // no audit path configured
	params := map[string]any{
		"seriesIds": []any{"series_1"}, "range": rangeParams(0, 5),
		"discoveryVersion": "v1", "mode": "history",
		"budget": map[string]any{"maxRequests": 10.0, "maxBytes": 1e9},
	}
	_, aerr := r.dispatch("fetch_plan", params)
	if aerr == nil || aerr.Code != domain.ErrUnavailable ||
		!strings.Contains(aerr.Message, "audit log required") {
		t.Fatalf("fetch_plan without audit: %+v want UNAVAILABLE audit-required", aerr)
	}
	// Read-only operations remain available without an audit path.
	if _, aerr := r.dispatch("capabilities_list", map[string]any{}); aerr != nil {
		t.Fatalf("capabilities_list without audit must work: %+v", aerr)
	}
}

func TestAuditPersistenceFailureIsVisible(t *testing.T) {
	r := newRig(t)
	r.svc.Audit = failingAudit{}
	_, aerr := r.dispatch("capabilities_list", map[string]any{})
	if aerr == nil || aerr.Code != domain.ErrUnavailable ||
		!strings.Contains(aerr.Message, "audit persistence failed") {
		t.Fatalf("capabilities_list with broken audit: %+v want visible UNAVAILABLE", aerr)
	}
}
