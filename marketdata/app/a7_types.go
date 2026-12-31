package app

import (
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// A7 persistence ports (audit, deletion, maintenance). WHY ports:
// app stays independent of SQLite (01 boundary).

type AuditEntry struct {
	Timestamp   string `json:"timestamp"`
	RequestID   string `json:"requestId"`
	ActorID     string `json:"actorId"`
	OperationID string `json:"operationId"`
	Outcome     string `json:"outcome"`
	ErrorCode   string `json:"errorCode,omitempty"`
	Right       string `json:"right,omitempty"`
}

type AuditFilter struct {
	ActorID     string
	OperationID string
	Start       time.Time
	End         time.Time
	Limit       int
	Offset      int
}

type AuditPort interface {
	AppendAudit(e AuditEntry) error
	AuditList(f AuditFilter) ([]AuditEntry, error)
}

type DeletePlan struct {
	ID           string         `json:"planId"`
	ActorID      string         `json:"actorId"`
	PlanHash     string         `json:"planHash"`
	ObjectIDs    []string       `json:"objectIds"`
	Children     []string       `json:"children"`
	Pins         []string       `json:"pins"`
	Blocked      []string       `json:"blocked"`
	ExpectedVers map[string]int `json:"expectedVersions"`
	LogicalBytes int64          `json:"logicalBytes"`
	Freeable     int64          `json:"freeableBytes"`
	ExpiresAt    time.Time      `json:"expiresAt"`
	// OperatorChannelRequired records the 09 R3 separation invariant.
	OperatorChannelRequired bool `json:"operatorChannelRequired"`
}

type DeletePlanPort interface {
	SaveDeletePlan(p DeletePlan) error
	GetDeletePlan(id string) (DeletePlan, bool, error)
	IssueOperatorApproval(approvalID, planID, planHash, operatorID, actorID string, ttl time.Duration) error
	ConsumeApproval(approvalID, planID, planHash, actorID string) (string, error)
	AppendDeleteJournal(id, planID, actorID, approvalID, objectIDs, state string) error
	TombstoneObject(hash string) error
	RemoveUnreferencedCAS(hash string) error
	ChildrenOf(id string) ([]string, error)
	ActivePins(snapshotID string) ([]string, error)
	PinsForObject(hash string) ([]string, error)
	// ObjectBytes reports CAS size and whether the hash exists. WHY a
	// bool instead of 0/nil: ObjectBytes previously returned (0, nil)
	// for unknown hashes, so delete_preview happily produced a 0-byte
	// plan for invented IDs (Befund B5) instead of failing closed.
	ObjectBytes(hash string) (int64, bool, error)
}

type MaintenanceReport struct {
	ID             string   `json:"reportId"`
	CapabilityID   string   `json:"capabilityId"`
	EvidenceIDs    []string `json:"evidenceIds"`
	Classification string   `json:"classification"`
	Description    string   `json:"description"`
	ActorID        string   `json:"actorId"`
	IdempotencyKey string   `json:"-"`
	CreatedAt      string   `json:"createdAt"`
}

type MaintenancePort interface {
	SaveMaintenanceReport(r MaintenanceReport) error
	MaintenanceReports(capabilityID string) ([]MaintenanceReport, error)
}

type CoverageInterval struct {
	SeriesID string         `json:"seriesId"`
	Window   domain.Range   `json:"window"`
	Gaps     []domain.Range `json:"gaps"`
	Evidence []string       `json:"evidenceIds"`
	Local    bool           `json:"local"`
	Remote   string         `json:"remoteStatus"` // NOT_RUN: no online probe in plan/start (03)
	// Slot accounting per 09-handoff-contract line 40: expected/observed
	// slots and ratio, or a reason when the listing epoch is unknown.
	// WHY explicit denominatorOk: an unknown denominator must never
	// paint the infocard bar red or green (plan §4.1).
	ExpectedSlots int  `json:"expectedSlots"`
	ObservedSlots int  `json:"observedSlots"`
	Duplicates    int  `json:"duplicates"`
	DenominatorOk bool `json:"denominatorOk"`
	// WHY listingState (Fixplan §3): confirmed|missing_listing|
	// not_registered|read_error — Anzeige (StockBar) und Freigabe
	// (fetch gate) lesen denselben Beleg statt Reason-Text zu raten.
	ListingState string `json:"listingState,omitempty"`
	Coverage     string `json:"coverage,omitempty"`
	Reason       string `json:"reason,omitempty"`
}
