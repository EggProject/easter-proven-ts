// Package testenvironment locates external tools for tests. A missing tool
// skips the test locally but fails it in continuous integration (CI or
// GITHUB_ACTIONS set), so continuous integration can never pass by skipping.
package testenvironment

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// InContinuousIntegration reports whether the tests run in continuous integration.
func InContinuousIntegration() bool {
	return os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != ""
}

func missing(test *testing.T, what string) {
	test.Helper()

	if InContinuousIntegration() {
		test.Fatalf("%s is required in continuous integration but was not found", what)
	}

	test.Skipf("%s not found; skipping locally (this fails in continuous integration)", what)
}

// Z3 returns the pinned z3 binary: EASTER_PROVEN_TS_Z3, then <repository>/.tools/z3/z3.
func Z3(test *testing.T) string {
	test.Helper()

	for _, candidate := range []string{
		os.Getenv("EASTER_PROVEN_TS_Z3"),
		filepath.Join(RepositoryRoot(), ".tools", "z3", "z3"),
	} {
		if candidate == "" {
			continue
		}

		executable, lookError := exec.LookPath(candidate)
		if lookError == nil {
			return executable
		}
	}

	missing(test, "z3 (run npm run z3:install)")

	return ""
}

// Node returns the node binary.
func Node(test *testing.T) string {
	test.Helper()

	executable, nodeError := exec.LookPath("node")
	if nodeError != nil {
		missing(test, "node")
	}

	return executable
}

// RepositoryRoot returns the repository root.
func RepositoryRoot() string {
	// This file is in packages/plugin/go/internal/testenvironment.
	const thisFunction, directoriesBelowRoot = 0, 5

	_, here, _, found := runtime.Caller(thisFunction)
	if !found {
		panic("testenvironment: the location of this source file is unknown")
	}

	root := filepath.Dir(here)
	for range directoriesBelowRoot {
		root = filepath.Dir(root)
	}

	return root
}
