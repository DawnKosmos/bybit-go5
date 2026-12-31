package app_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

func TestArtifactDownloadRoundtripFileNameAndErrors(t *testing.T) {
	r := analyzeRig(t)
	previewCSV := func(snaps []any, rangeP map[string]any, fields []any, wantRows int) (string, string) {
		t.Helper()
		env, aerr := r.dispatch("export_preview", map[string]any{
			"snapshotIds": snaps, "profile": "new-csv", "range": rangeP,
			"fieldIds": fields, "recipe": map[string]any{},
		})
		if aerr != nil {
			t.Fatalf("export_preview: %+v", aerr)
		}
		var pv struct {
			PlanID          string `json:"planId"`
			PlanHash        string `json:"planHash"`
			QualityDecision string `json:"qualityDecision"`
			Rows            int    `json:"rows"`
		}
		decodeInto(t, env.Result, &pv)
		if pv.QualityDecision != "pass" || pv.Rows != wantRows {
			t.Fatalf("preview=%+v", pv)
		}
		return pv.PlanID, pv.PlanHash
	}
	fields := []any{"openTime", "open", "high", "low", "close", "volume"}
	planID, planHash := previewCSV([]any{"snap_q"}, rangeParams(0, 5), fields, 4)
	env, aerr := r.dispatch("export_start", map[string]any{
		"planId": planID, "planHash": planHash, "idempotencyKey": "dl-1",
	})
	if aerr != nil {
		t.Fatalf("export_start: %+v", aerr)
	}
	job := env.Result.(app.Job)
	if job.State != app.JobSucceeded {
		t.Fatalf("job=%+v", job)
	}
	artifactHash, _ := job.Payload["artifactHash"].(string)
	if len(artifactHash) != 64 {
		t.Fatalf("artifactHash=%q", artifactHash)
	}

	var dl app.ArtifactDownloadResult
	envDL, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": artifactHash})
	if aerr != nil {
		t.Fatalf("artifact_download: %+v", aerr)
	}
	decodeInto(t, envDL.Result, &dl)
	if dl.ArtifactID != artifactHash || dl.SHA256 != artifactHash {
		t.Fatalf("download meta=%+v", dl)
	}
	if dl.FileName != "bybit_BTCUSDT_2026-01-01_2026-01-01_new-csv.csv" {
		t.Fatalf("fileName=%q", dl.FileName)
	}
	raw, derr := base64.StdEncoding.DecodeString(dl.ContentBase64)
	if derr != nil {
		t.Fatalf("base64: %v", derr)
	}
	if len(raw) != dl.Size {
		t.Fatalf("size=%d decoded=%d", dl.Size, len(raw))
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != artifactHash {
		t.Fatalf("sha256 mismatch: %s vs %s", hex.EncodeToString(sum[:]), artifactHash)
	}
	stored, err := r.store.GetBytes(artifactHash)
	if err != nil || string(stored) != string(raw) {
		t.Fatalf("CAS roundtrip mismatch err=%v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if lines[0] != "openTime,open,high,low,close,volume" || len(lines) != 5 {
		t.Fatalf("csv head=%q lines=%d", lines[0], len(lines))
	}

	// Spot series: filename carries market/symbol/range/profile (plan §5).
	if err := r.store.RegisterInstrument("instr_spot_ETHUSDT", "ETHUSDT", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.PublishBarsPage("spotjob", "instr_spot_ETHUSDT", "snap_spot", "cur",
		barsRange("instr_spot_ETHUSDT", 0, 5, nil), []byte(`{"retCode":0,"spot":1}`)); err != nil {
		t.Fatal(err)
	}
	spotPlan, spotHash := previewCSV([]any{"snap_spot"}, rangeParams(0, 1440), fields, 5)
	envSpot, aerr := r.dispatch("export_start", map[string]any{
		"planId": spotPlan, "planHash": spotHash, "idempotencyKey": "dl-spot",
	})
	if aerr != nil {
		t.Fatalf("spot export_start: %+v", aerr)
	}
	spotJob := envSpot.Result.(app.Job)
	spotArtifact, _ := spotJob.Payload["artifactHash"].(string)
	var dlSpot app.ArtifactDownloadResult
	envSpotDL, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": spotArtifact})
	if aerr != nil {
		t.Fatalf("spot artifact_download: %+v", aerr)
	}
	decodeInto(t, envSpotDL.Result, &dlSpot)
	if dlSpot.FileName != "bybit_spot_ETHUSDT_2026-01-01_2026-01-02_new-csv.csv" {
		t.Fatalf("spot fileName=%q", dlSpot.FileName)
	}

	// Field / profile errors stay visible.
	if _, aerr := r.dispatch("export_preview", map[string]any{
		"snapshotIds": []any{"snap_q"}, "profile": "new-csv", "range": rangeParams(0, 5),
		"fieldIds": []any{"bogusField"}, "recipe": map[string]any{},
	}); aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("field error: %+v", aerr)
	}
	if _, aerr := r.dispatch("export_preview", map[string]any{
		"snapshotIds": []any{"snap_q"}, "profile": "legacy-csv", "range": rangeParams(0, 5),
		"fieldIds": fields, "recipe": map[string]any{},
	}); aerr == nil || aerr.Code != domain.ErrUnavailable {
		t.Fatalf("legacy profile error: %+v", aerr)
	}
	if _, aerr := r.dispatch("export_preview", map[string]any{
		"snapshotIds": []any{"snap_q"}, "profile": "nope", "range": rangeParams(0, 5),
		"fieldIds": fields, "recipe": map[string]any{},
	}); aerr == nil || aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("unknown profile error: %+v", aerr)
	}

	// Download errors: missing, malformed, unknown field, missing right, corrupt bytes.
	if _, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": strings.Repeat("a", 64)}); aerr == nil ||
		aerr.Code != domain.ErrNotFound {
		t.Fatalf("missing artifact: %+v", aerr)
	}
	if _, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": "../../etc/passwd"}); aerr == nil ||
		aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("malformed artifactId: %+v", aerr)
	}
	if _, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": artifactHash, "bogus": 1}); aerr == nil ||
		aerr.Code != domain.ErrInvalidInput {
		t.Fatalf("unknown field: %+v", aerr)
	}
	noRead := withRights(r.actor, func(m map[string]bool) { delete(m, "read") })
	if _, aerr := r.svc.Dispatch(app.Request{OperationID: "artifact_download", Actor: noRead,
		Params: map[string]any{"artifactId": artifactHash}}); aerr == nil || aerr.Code != domain.ErrForbidden {
		t.Fatalf("missing read right: %+v", aerr)
	}
	if err := os.WriteFile(r.store.CASPath(artifactHash), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, aerr := r.dispatch("artifact_download", map[string]any{"artifactId": artifactHash}); aerr == nil ||
		aerr.Code != domain.ErrStorageBlocked || !strings.Contains(aerr.Message, "integrity") {
		t.Fatalf("corrupt artifact: %+v", aerr)
	}
}
