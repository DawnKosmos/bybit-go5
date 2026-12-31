package app

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ContractVersion is the envelope generation (03). A meaning change bumps
// the major version; additive optional output fields stay compatible.
const ContractVersion = 1

// Request is the transport-neutral invocation. WHY actor outside params:
// the actor comes from the authenticated channel, never from free JSON (03).
type Request struct {
	OperationID string         `json:"operationId"`
	Actor       Actor          `json:"-"`
	Params      map[string]any `json:"params,omitempty"`
	RequestID   string         `json:"requestId,omitempty"`
}

// Envelope is the shared success shape of HTTP and MCP (03 "Aufruf und
// Ergebnis"). MCP returns the same structured object.
type Envelope struct {
	RequestID       string   `json:"requestId"`
	ContractVersion int      `json:"contractVersion"`
	Timestamp       string   `json:"timestamp"` // UTC RFC3339
	Generation      int64    `json:"generation"`
	Result          any      `json:"result,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
	NextCursor      string   `json:"nextCursor,omitempty"`
}

// Clock is the time port. WHY fixture clock: deterministic tests need a
// controllable now; production wiring injects the system clock (cmd, A2+).
type Clock interface {
	Now() time.Time
}

// FixtureClock is a fixed-time clock for contract tests and offline runs.
type FixtureClock struct{ T time.Time }

func (c FixtureClock) Now() time.Time { return c.T }

// Actor is the locally modelled identity with resource-scoped rights.
// WHY default-deny: a fresh actor has no rights until the operator grants
// them (03 security contract); nothing self-registers.
type Actor struct {
	ID     string
	Rights map[string]bool
}

func (a Actor) HasRight(right string) bool {
	return a.ID != "" && a.Rights[right]
}

var _ = domain.ErrForbidden
