package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
)

const (
	solverFile = "/solver/z3"
	// readableByOwner is the permission of a file that only its owner reads and writes.
	readableByOwner = 0o600
)

// TestCodeOfPackagesIsAnInputOfTheBundler verifies that a bundler that keeps results
// gets the files of the packages beside those of the solver, each with its digest and
// its real path: it runs the plugin again when one of them changes.
func TestCodeOfPackagesIsAnInputOfTheBundler(test *testing.T) {
	test.Parallel()

	folder, linkError := filepath.EvalSymlinks(test.TempDir())
	if linkError != nil {
		test.Fatal(linkError)
	}

	stored, linked := filepath.Join(folder, "stored.js"), filepath.Join(folder, "linked.js")

	writeError := os.WriteFile(stored, []byte("export {};\n"), readableByOwner)
	if writeError != nil {
		test.Fatal(writeError)
	}

	linkError = os.Symlink(stored, linked)
	if linkError != nil {
		test.Fatal(linkError)
	}

	missing := filepath.Join(folder, "missing.js")

	var result analyze.Result

	result.PackageFiles = map[string]string{linked: "digest of the code", missing: ""}

	var binary solvers.Binary

	binary.Digests = map[string]string{solverFile: "digest of the solver"}
	binary.RealPaths = map[string]string{solverFile: solverFile}

	inputs := hostInputs(&result, &binary)

	for name, expected := range map[string]hostInput{
		solverFile: {digest: "digest of the solver", realPath: solverFile},
		linked:     {digest: "digest of the code", realPath: stored},
		missing:    {digest: "", realPath: ""},
	} {
		if inputs[name] != expected {
			test.Errorf("%s: got %v, want %v", name, inputs[name], expected)
		}
	}
}

// TestAbsentFileIsNull holds that ttsc gets null for the digest of a file that is not
// there: it takes an empty text for a change, and runs the plugin on every build.
func TestAbsentFileIsNull(test *testing.T) {
	test.Parallel()

	if textOrNull("") != nil || *textOrNull(solverFile) != solverFile {
		test.Error("only the empty text is null")
	}
}
