// Package testenv locates external tools for tests. A missing tool skips the
// test locally but fails it in CI (CI or GITHUB_ACTIONS set), so CI can never
// pass by skipping.
package testenvironment

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// InCI reports whether the tests run in continuous integration.
func InContinuousIntegration() bool {
	return os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != ""
}

func missing(test *testing.T, what string) {
	test.Helper()

	if InContinuousIntegration() {
		test.Fatalf("%s is required in CI but was not found", what)
	}

	test.Skipf("%s not found; skipping locally (this fails in CI)", what)
}

// Z3 returns the pinned z3 binary: TS_CONTRACTS_Z3, then <repo>/.tools/z3/z3.
func Z3(test *testing.T) string {
	test.Helper()

	if text := os.Getenv("TS_CONTRACTS_Z3"); text != "" {
		if _, z3Error := os.Stat(text); z3Error == nil {
			return text
		}
	}

	_, here, _, _ := runtime.Caller(0)

	text := filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "..", ".tools", "z3", "z3")
	if _, z3Error := os.Stat(text); z3Error == nil {
		return text
	}

	missing(test, "z3 (run npm run z3:install)")

	return ""
}

// Node returns the node binary.
func Node(test *testing.T) string {
	test.Helper()

	text, nodeError := exec.LookPath("node")
	if nodeError != nil {
		missing(test, "node")
	}

	return text
}

// RepoRoot returns the repository root.
func RepositoryRoot() string {
	_, here, _, _ := runtime.Caller(0)

	return filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "..")
}
