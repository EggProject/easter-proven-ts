// Package testenvironment locates external tools for tests. A missing tool
// skips the test locally but fails it in continuous integration (CI or
// GITHUB_ACTIONS set), so continuous integration can never pass by skipping.
package testenvironment

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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

// locateZ3 finds z3 once for all tests of a package: to verify the binary its 30 MB
// are read, which took longer than most proofs.
//
//nolint:gochecknoglobals // the tests of a package share it on purpose
var locateZ3 = sync.OnceValues(func() (*solvers.Binary, error) {
	binary, locateError := solvers.Locate(solvers.Z3, RepositoryRoot())
	if locateError != nil {
		return nil, fmt.Errorf("locating z3: %w", locateError)
	}

	verifyError := binary.Verify()
	if verifyError != nil {
		return nil, fmt.Errorf("verifying z3: %w", verifyError)
	}

	return binary, nil
})

// Z3 returns the z3 binary of the platform package the repository builds
// (npm run solvers:build), found and verified as the plugin finds and
// verifies it.
func Z3(test *testing.T) string {
	test.Helper()

	binary, locateError := locateZ3()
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

// LibraryContract is a condition type @easter-proven-ts/types declares.
type LibraryContract struct {
	Name, Base, Condition string
}

// LibraryContracts returns every condition type @easter-proven-ts/types
// declares, in the order of its declaration file. A declaration it cannot read
// fails the test, so no type is left out.
func LibraryContracts(test *testing.T) []LibraryContract {
	test.Helper()

	const nameGroup, baseGroup, conditionGroup, none = 1, 2, 3, 0

	source, readError := os.ReadFile(filepath.Join(RepositoryRoot(), "packages", "types", "index.d.ts"))
	if readError != nil {
		test.Fatalf("the types of the library: %v", readError)
	}

	declaration := regexp.MustCompile(`type (\w+)\s*=\s*Contract<\s*(\w+),\s*"([^"]*)"\s*>;`)
	matches := declaration.FindAllStringSubmatch(string(source), settings.EveryMatch)

	contracts := make([]LibraryContract, len(matches))
	for index, match := range matches {
		contracts[index] = LibraryContract{
			Name: match[nameGroup], Base: match[baseGroup], Condition: match[conditionGroup],
		}
	}

	if declared := strings.Count(string(source), "Contract<"); declared == none || declared != len(contracts) {
		test.Fatalf("read %d of the %d condition types of the library", len(contracts), declared)
	}

	return contracts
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
