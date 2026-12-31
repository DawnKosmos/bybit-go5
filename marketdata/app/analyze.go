package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// SnapshotPort is the read port for snapshot-bound operations (A5).
// WHY snapshot-bound: every read names its immutable snapshot; a later
// revision publishes a new manifest and never rewrites the old one (02).
type SnapshotPort interface {
	SnapshotBars(snapshotID, seriesID string, r domain.Range) ([]domain.Bar, error)
	SnapshotSeries(snapshotID string) ([]string, error)
	SnapshotManifestEntries(snapshotID string) ([]string, error)
	SnapshotExists(snapshotID string) bool
	ListingStart(seriesID string) (time.Time, bool)
	RawFields(snapshotID string) ([]FieldInfo, error)
	// ListSnapshots enumerates snapshots that hold bar objects for a
	// series, newest first (download-infokarte-plan §5 step 2).
	ListSnapshots(seriesID string) ([]SnapshotInfo, error)
}

// SnapshotInfo is the metadata of one logical snapshot for a series.
// WHY no bar rows: the infocard resolves "Datenstand" and export pinning
// from manifest/bar_object metadata only; reading Parquet for every
// snapshot would blow the read budget (plan §4.1/§5).
type SnapshotInfo struct {
	SnapshotID     string `json:"snapshotId"`
	CreatedAt      string `json:"createdAt"`
	Start          string `json:"start,omitempty"`
	End            string `json:"end,omitempty"`
	BarObjectCount int    `json:"barObjectCount"`
	Bytes          int64  `json:"bytes"`
}

// ArtifactStore persists rendered export bytes content-addressed.
type ArtifactStore interface {
	PutBytes(b []byte) (string, error)
	// GetBytes reads an artifact back by content hash (A6 recipe
	// results / analysis exports). Missing objects are errors.
	GetBytes(hash string) ([]byte, error)
}

// ExportPlanStore persists export previews for hash-bound starts.
type ExportPlanStore interface {
	SaveExportPlan(p ExportPlan) error
	GetExportPlan(id string) (ExportPlan, bool, error)
}

type ExportPlan struct {
	ID              string       `json:"planId"`
	ActorID         string       `json:"actorId"`
	Profile         string       `json:"profile"`
	SnapshotIDs     []string     `json:"snapshotIds"`
	Range           domain.Range `json:"range"`
	FieldIDs        []string     `json:"fieldIds"`
	Fingerprint     string       `json:"fingerprint"`
	ContentHash     string       `json:"contentHash"`
	QualityDecision string       `json:"qualityDecision"`
	Rows            int          `json:"rows"`
	PlanHash        string       `json:"planHash"`
	// ResultArtifactID binds analysis exports to a recipe result
	// artifact instead of snapshot bars (A6, 03 recipe export).
	ResultArtifactID string `json:"resultArtifactId,omitempty"`
}

// --- opaque pagination cursor (03): bound to actor/snapshot/filter ---

type cursorPayload struct {
	Offset int    `json:"o"`
	Hash   string `json:"h"`
}

func encodeCursor(offset int, bindingHash string) string {
	b, _ := json.Marshal(cursorPayload{Offset: offset, Hash: bindingHash})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursorPayload, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursorPayload{}, err
	}
	var c cursorPayload
	if err := json.Unmarshal(b, &c); err != nil {
		return cursorPayload{}, err
	}
	return c, nil
}

func cursorBinding(actorID, snapshotID string, parts ...string) string {
	all := append([]string{actorID, snapshotID}, parts...)
	return PayloadHash("cursor", all...)
}

var _ = fmt.Sprintf
