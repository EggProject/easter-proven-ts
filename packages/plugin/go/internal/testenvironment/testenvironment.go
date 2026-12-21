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

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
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

// Z3 returns the z3 binary of the platform package the repository builds
// (npm run solvers:build), found and verified as the plugin finds and
// verifies it.
func Z3(test *testing.T) string {
	test.Helper()

	binary, locateError := solvers.Locate(solvers.Z3, RepositoryRoot())
	if locateError != nil {
		missing(test, "z3 (run npm run solvers:build): "+locateError.Error())

		return ""
	}

	return binary.Executable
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
