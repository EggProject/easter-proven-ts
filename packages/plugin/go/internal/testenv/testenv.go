// Package testenv locates external tools for tests. A missing tool skips the
// test locally but fails it in CI (CI or GITHUB_ACTIONS set), so CI can never
// pass by skipping.
package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// InCI reports whether the tests run in continuous integration.
func InCI() bool { return os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "" }

func missing(t *testing.T, what string) {
	t.Helper()
	if InCI() {
		t.Fatalf("%s is required in CI but was not found", what)
	}
	t.Skipf("%s not found; skipping locally (this fails in CI)", what)
}

// Z3 returns the pinned z3 binary: TS_CONTRACTS_Z3, then <repo>/.tools/z3/z3.
func Z3(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("TS_CONTRACTS_Z3"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	_, here, _, _ := runtime.Caller(0)
	p := filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "..", ".tools", "z3", "z3")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	missing(t, "z3 (run npm run z3:install)")
	return ""
}

// Node returns the node binary.
func Node(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("node")
	if err != nil {
		missing(t, "node")
	}
	return p
}

// RepoRoot returns the repository root.
func RepoRoot() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "..")
}
