package acceptance_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type browserResult struct {
	ColdMs          float64   `json:"coldMs"`
	FirstChart      float64   `json:"firstChart"`
	OptionCount     int       `json:"optionCount"`
	ChartSwitches   []float64 `json:"chartSwitches"`
	LocalSelections []float64 `json:"localSelections"`
	ChartP95        float64   `json:"chartP95"`
	SelectionP95    float64   `json:"selectionP95"`
	MountCycles     struct {
		Clean    bool `json:"clean"`
		EndClean bool `json:"endClean"`
	} `json:"mountCycles"`
	Requests      int      `json:"requests"`
	External      []string `json:"external"`
	Errors        []string `json:"errors"`
	APIMax        float64  `json:"apiMax"`
	ChromeVersion string   `json:"chromeVersion"`
	Passed        bool     `json:"passed"`
}

// E8c visible browser acceptance (05 + overlay 2026-12-22): Chromium runs
// headed on DISPLAY=:0 so Sebastian can watch the click path live. Guarded
// by E8C_BROWSER=1 so default go test stays independent of a GUI.
func TestE8cBrowserVisibleMeasurement(t *testing.T) {
	if os.Getenv("E8C_BROWSER") != "1" {
		t.Skip("set E8C_BROWSER=1 for the visible Chromium acceptance run")
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Fatal("visible browser requires a display; headless is forbidden")
	}
	srv, fake := startMillionBarFixture(t)
	profile, err := os.MkdirTemp("/tmp/opencode", "e8c-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(profile) })
	out := filepath.Join(profile, "result.json")
	cmd := exec.Command("node", "e8c_browser.mjs")
	cmd.Env = append(os.Environ(),
		"E8C_URL="+srv.URL+"/ui/?snapshotId="+benchSnap+"&seriesId="+benchSeries,
		"E8C_CHROME=/usr/bin/chromium",
		"E8C_PROFILE="+profile,
		"E8C_OUT="+out)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	// WHY visible window: overlay 2026-12-22 forbids --headless; the CDP
	// harness drives the real desktop Chromium and closes it afterwards.
	t.Logf("E8c sichtbare Chromium-Fahrt startet: %s/ui/ (Chart-Wechsel, Heatmap, 10 Mount/Unmount)", srv.URL)
	if err := cmd.Run(); err != nil {
		t.Fatalf("browser harness failed: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var r browserResult
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 0 {
		t.Fatalf("browser triggered %d provider calls", fake.calls)
	}
	if r.OptionCount < 100 {
		t.Fatalf("expected >=100 instrument options, got %d", r.OptionCount)
	}
	if r.ColdMs >= 2000 {
		t.Fatalf("cold start %.2f ms >= 2000 ms", r.ColdMs)
	}
	if r.ChartP95 >= 500 {
		t.Fatalf("chart switch p95 %.2f ms >= 500 ms", r.ChartP95)
	}
	if r.SelectionP95 >= 100 {
		t.Fatalf("local selection p95 %.2f ms >= 100 ms", r.SelectionP95)
	}
	if !r.MountCycles.Clean || !r.MountCycles.EndClean {
		t.Fatalf("mount/unmount cleanup leaked: %+v", r.MountCycles)
	}
	if len(r.External) != 0 || len(r.Errors) != 0 {
		t.Fatalf("external=%v errors=%v", r.External, r.Errors)
	}
	if r.APIMax > 1024*1024 {
		t.Fatalf("response ceiling exceeded: %.0f B", r.APIMax)
	}
	if !r.Passed {
		t.Fatal("browser harness reported passed=false")
	}
	section := fmt.Sprintf(`<!-- E8C-BROWSER -->
## Sichtbare Browserfahrt (Chromium, DISPLAY=:0)

Referenz: %s, 1 Mio. Bars / 100 Instrumentoptionen / 10.000 Katalogeinträge,
statischer Vite-Build (Buildhash im Commit), p95 nach Nearest Rank,
sichtbarer Fensterbetrieb (kein --headless), CDP-Klickweg:
Quellen → Chart (30 Wechsel) → Heatmap (30 lokale Auswahlen) →
10 Mount/Unmount-Zyklen über die mount()-Schnittstelle.

| Messung | Ergebnis | Ziel (05) | Status |
|---|---|---|---|
| Erster bedienbarer Bildschirm (kalt) | %.2f ms | < 2000 ms | %s |
| Chart-Wechsel p95 warm (%d Läufe, erster %.2f ms) | %.2f ms | < 500 ms | %s |
| Lokale Auswahlreaktion p95 (%d Läufe) | %.2f ms | < 100 ms | %s |
| Mount/Unmount (10 Zyklen, Canvas/Root/Intervals) | %s | keine Reste | %s |
| Netzwerk (%d Anfragen; extern / Fehler / max. Antwort) | %d / %d / %.0f B | keine Fremdaufrufe, ≤ 1 MiB | %s |

Kein Providerverkehr (Fixture-Zähler 0), keine Console-Fehler.
`, r.ChromeVersion, r.ColdMs, status(r.ColdMs, 2000),
		len(r.ChartSwitches), r.FirstChart, r.ChartP95, status(r.ChartP95, 500),
		len(r.LocalSelections), r.SelectionP95, status(r.SelectionP95, 100),
		"sauber", status(0, 1),
		r.Requests, len(r.External), len(r.Errors), r.APIMax,
		status(float64(len(r.External)+len(r.Errors)), 1))
	doc := filepath.Join("..", "..", "docs", "round-two", "A8-messbericht.md")
	prev, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	base := string(prev)
	if i := strings.Index(base, "<!-- E8C-BROWSER -->\n"); i >= 0 {
		base = base[:i]
	}
	if err := os.WriteFile(doc, []byte(base+section), 0o644); err != nil {
		t.Fatal(err)
	}
}
