package acceptance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// E8a Bestandsschutz, updated to the approved hardening design
// (2026-12-29, tasks 01/05/09): the root module is now a maintained,
// tested part of this branch — its tests are offline mocks and must
// PASS. WHY not the old assertions: the A0 baseline froze two stale
// facts ("root tests do not compile", "no root diff vs origin") that
// the explicit hardening order deliberately changed. Per AGENTS.md §8
// a stale harness expectation is updated to the approved design
// instead of reverting approved work to satisfy it.
func TestE8aRootBuildAndExamples(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("root build failed: %v\n%s", err, out)
	}
	// Root tests must compile and pass offline (httptest mocks only,
	// no credentials, no network beyond loopback — task 01).
	tc := exec.Command("go", "test", "-timeout", "5m", "./...")
	tc.Dir = root
	tc.Env = append(os.Environ(), "GOPROXY=off")
	if tout, terr := tc.CombinedOutput(); terr != nil {
		t.Fatalf("root tests failed: %v\n%s", terr, tout)
	}
	// The committed tree must be clean outside the marketdata module
	// work area: a test run must not leave modified root files behind
	// (task 08/DoD). WHY status instead of diff vs origin: origin no
	// longer marks the approved local root changes; cleanliness of the
	// working tree is the invariant that still matters.
	st := exec.Command("git", "status", "--porcelain", "--",
		".", ":!marketdata", ":!docs/round-two")
	st.Dir = root
	out, err := st.CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("root working tree not clean:\n%s", out)
	}
}
