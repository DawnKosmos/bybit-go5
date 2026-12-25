package acceptance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// E8a Bestandsschutz: root module and examples remain untouched and
// build against the A0 baseline. make check's pre-existing failure
// (stale root tests referencing removed methods) is documented in
// A0-baseline.md and deliberately NOT repaired inside A0-A8 scope.
func TestE8aRootBuildAndExamples(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("root build failed: %v\n%s", err, out)
	}
	// Root diff vs origin/dev/data-monster must be empty (only the
	// marketdata module and docs/round-two carry A0-A8 work).
	diff := exec.Command("git", "diff", "--name-only", "origin/dev/data-monster", "--",
		".", ":!marketdata", ":!docs/round-two")
	diff.Dir = root
	out, err := diff.CombinedOutput()
	if err != nil {
		t.Fatalf("git diff: %v %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("root files changed outside scope:\n%s", out)
	}
	// Compile-only root tests show exactly the known baseline failures.
	tc := exec.Command("go", "test", "-run", "^$", "./...")
	tc.Dir = root
	tc.Env = append(os.Environ(), "GOPROXY=off")
	tout, terr := tc.CombinedOutput()
	if terr == nil {
		t.Fatal("root test compilation unexpectedly changed from A0 baseline")
	}
	for _, marker := range []string{"account_test.go:15", "GetWalletBalance", "authentification_test.go:26", "market_test.go:12"} {
		if !strings.Contains(string(tout), marker) {
			t.Fatalf("baseline marker %q missing from root compile output:\n%s", marker, tout)
		}
	}
}
