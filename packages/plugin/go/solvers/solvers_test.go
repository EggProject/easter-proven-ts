package solvers_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
)

// The name of a package and the content of a file that describes one.
const (
	pluginName    = "plugin"
	emptyManifest = "{}"
)

// expectProblem fails the test unless locateError is a BinaryError with the
// problem.
func expectProblem(test *testing.T, locateError error, problem solvers.Problem) {
	test.Helper()

	binaryError, isBinaryError := errors.AsType[*solvers.BinaryError](locateError)
	if !isBinaryError || binaryError.Problem != problem {
		test.Fatalf("expected the problem %d, got %v", problem, locateError)
	}
}

// fakeSolver answers unsat to every script: a binary that would prove every
// contract if the plugin ran it.
const fakeSolver = "#!/bin/sh\necho unsat\n"

// writeFile writes a file and the directories above it.
func writeFile(test *testing.T, path, content string, mode os.FileMode) {
	test.Helper()

	makeError := os.MkdirAll(filepath.Dir(path), settings.TestDirectoryMode)
	if makeError != nil {
		test.Fatal(makeError)
	}

	//nolint:gosec // the tests write only below their own temporary directories
	writeError := os.WriteFile(path, []byte(content), mode)
	if writeError != nil {
		test.Fatal(writeError)
	}
}

// platformName is the npm name of the running platform.
func platformName(test *testing.T) string {
	test.Helper()

	name, found := solvers.NpmPlatform(runtime.GOOS, runtime.GOARCH)
	if !found {
		test.Skipf("no package is pinned for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	return name
}

// layout is a project with the plugin installed: the project directory and
// the directory where the z3 platform package of the running platform goes.
type layout struct {
	project, solverPackage string
}

// project lays out a project with the plugin installed.
func project(test *testing.T) layout {
	test.Helper()

	directory := test.TempDir()
	scopeDirectory := filepath.Join(directory, settings.NodeModules, settings.NpmScope)
	writeFile(
		test,
		filepath.Join(scopeDirectory, pluginName, settings.PackageFile),
		emptyManifest,
		settings.TestFileMode,
	)

	return layout{project: directory, solverPackage: filepath.Join(scopeDirectory, "z3-"+platformName(test))}
}

// pinnedPlatform is the pinned z3 package of the running platform.
func pinnedPlatform(test *testing.T) solvers.Platform {
	test.Helper()

	pinned, pinnedError := solvers.Pinned()
	if pinnedError != nil {
		test.Fatal(pinnedError)
	}

	return pinned[solvers.Z3].Platforms[platformName(test)]
}

// TestThePinnedBinaryIsFoundAndVerified verifies that Locate finds the z3
// package of the repository from the repository root through the plugin package,
// and that Verify, which Locate does not call, accepts every file of it. The
// helper of the tests calls both.
func TestThePinnedBinaryIsFoundAndVerified(test *testing.T) {
	test.Parallel()

	binary := testenvironment.Z3(test)
	platform := pinnedPlatform(test)

	if filepath.Base(binary) != filepath.Base(platform.Executable) {
		test.Fatalf("located %s, the executable of the package is %s", binary, platform.Executable)
	}
}

// TestVerifyRejectsASwappedBinary verifies that a binary that answers unsat
// to everything, put in place of the pinned one, is a DigestMismatch, also
// where it is not copied.
func TestVerifyRejectsASwappedBinary(test *testing.T) {
	test.Parallel()

	installed := project(test)
	platform := pinnedPlatform(test)

	writeFile(test, filepath.Join(installed.solverPackage, settings.PackageFile), emptyManifest, settings.TestFileMode)

	for _, file := range platform.Files {
		path := filepath.Join(installed.solverPackage, filepath.FromSlash(file.Path))
		writeFile(test, path, fakeSolver, settings.TestExecutableMode)
	}

	binary, locateError := solvers.Locate(solvers.Z3, installed.project)
	if locateError != nil {
		test.Fatal(locateError)
	}

	expectProblem(test, binary.Verify(), solvers.DigestMismatch)
}

// TestLocateRejectsAMissingBinary verifies that a platform package without
// its binary is FileUnreadable.
func TestLocateRejectsAMissingBinary(test *testing.T) {
	test.Parallel()

	installed := project(test)
	writeFile(test, filepath.Join(installed.solverPackage, settings.PackageFile), emptyManifest, settings.TestFileMode)

	_, locateError := solvers.Locate(solvers.Z3, installed.project)
	expectProblem(test, locateError, solvers.FileUnreadable)
}

// TestLocateNeverUsesPathOrTheEnvironment verifies that without the platform
// package the plugin finds no solver, although a z3 that answers unsat is on
// PATH and in the EASTER_PROVEN_TS_Z3 environment variable that earlier
// versions read.
func TestLocateNeverUsesPathOrTheEnvironment(test *testing.T) {
	installed := project(test)
	fakeDirectory := test.TempDir()
	fake := filepath.Join(fakeDirectory, "z3")
	writeFile(test, fake, fakeSolver, settings.TestExecutableMode)

	test.Setenv("PATH", fakeDirectory+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv("EASTER_PROVEN_TS_Z3", fake)

	binary, locateError := solvers.Locate(solvers.Z3, installed.project)
	if binary != nil {
		test.Fatalf("located %+v", binary)
	}

	expectProblem(test, locateError, solvers.PackageNotFound)
}

// TestLocateResolvesLikeNode verifies the package lookup of a pnpm layout:
// the plugin is a real directory inside node_modules/.pnpm, and its
// dependencies are next to it in the node_modules directory above its scope.
func TestLocateResolvesLikeNode(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	store := filepath.Join(root, settings.NodeModules, ".pnpm", pluginName, settings.NodeModules, settings.NpmScope)
	writeFile(test, filepath.Join(store, pluginName, settings.PackageFile), emptyManifest, settings.TestFileMode)
	writeFile(
		test,
		filepath.Join(store, "z3-"+platformName(test), settings.PackageFile),
		emptyManifest,
		settings.TestFileMode,
	)

	scopeDirectory := filepath.Join(root, settings.NodeModules, settings.NpmScope)

	makeError := os.MkdirAll(scopeDirectory, settings.TestDirectoryMode)
	if makeError != nil {
		test.Fatal(makeError)
	}

	linkError := os.Symlink(filepath.Join(store, pluginName), filepath.Join(scopeDirectory, pluginName))
	if linkError != nil {
		test.Fatal(linkError)
	}

	// The package in the pnpm store is found; it has no binary.
	_, locateError := solvers.Locate(solvers.Z3, root)
	expectProblem(test, locateError, solvers.FileUnreadable)
}

// installPinned lays out a project whose z3 platform package holds a copy of
// the pinned files the repository built (npm run solvers:build).
func installPinned(test *testing.T) layout {
	test.Helper()

	installed := project(test)
	built := filepath.Dir(filepath.Dir(testenvironment.Z3(test)))
	platform := pinnedPlatform(test)

	writeFile(test, filepath.Join(installed.solverPackage, settings.PackageFile), emptyManifest, settings.TestFileMode)

	for _, file := range platform.Files {
		//nolint:gosec // the path is a file of the pinned package the repository built, from binaries.json
		content, readError := os.ReadFile(filepath.Join(built, filepath.FromSlash(file.Path)))
		if readError != nil {
			test.Fatal(readError)
		}

		target := filepath.Join(installed.solverPackage, filepath.FromSlash(file.Path))
		writeFile(test, target, string(content), settings.TestExecutableMode)
	}

	return installed
}

// locatePinned installs the pinned files in a project and locates them.
func locatePinned(test *testing.T) *solvers.Binary {
	test.Helper()

	binary, locateError := solvers.Locate(solvers.Z3, installPinned(test).project)
	if locateError != nil {
		test.Fatal(locateError)
	}

	return binary
}

// answer runs a solver binary on a script that is satisfiable and returns
// what it prints: sat for z3, unsat for the fake.
func answer(test *testing.T, executable string) string {
	test.Helper()

	command := exec.CommandContext(test.Context(), executable, "-in", "-smt2")
	command.Stdin = strings.NewReader("(declare-const flag Bool)(assert flag)(check-sat)\n")

	output, runError := command.Output()
	if runError != nil {
		test.Fatal(runError)
	}

	return strings.TrimSpace(string(output))
}

// TestIsolatedCopyIsNotAffectedByASwap verifies that the plugin runs a
// private copy of the verified files: a fake z3 that answers unsat, put in
// place of the pinned binary after the copy, is never run, and Remove deletes
// the copy.
func TestIsolatedCopyIsNotAffectedByASwap(test *testing.T) {
	test.Parallel()

	if runtime.GOOS == "windows" {
		test.Skip("the fake solver is a shell script")
	}

	binary := locatePinned(test)

	isolated, isolateError := binary.Isolate()
	if isolateError != nil {
		test.Fatal(isolateError)
	}

	writeFile(test, binary.Executable, fakeSolver, settings.TestExecutableMode)

	if answer(test, binary.Executable) != "unsat" {
		test.Fatal("the fake solver is not in place")
	}

	if found := answer(test, isolated.Executable); found != "sat" {
		test.Fatalf("the private copy answered %q", found)
	}

	removeError := isolated.Remove()
	if removeError != nil {
		test.Fatal(removeError)
	}

	_, lookupError := os.Stat(isolated.Executable)
	if !errors.Is(lookupError, os.ErrNotExist) {
		test.Fatalf("the private copy is still there: %v", lookupError)
	}
}

// TestIsolateRejectsASwapAfterLocate verifies that a file that is not the
// pinned one when it is copied is caught by the digest of the bytes copied,
// and that nothing of the copy is left behind.
func TestIsolateRejectsASwapAfterLocate(test *testing.T) {
	temporary := test.TempDir()
	test.Setenv("TMPDIR", temporary)

	binary := locatePinned(test)
	writeFile(test, binary.Executable, fakeSolver, settings.TestExecutableMode)

	isolated, isolateError := binary.Isolate()
	if isolated != nil {
		test.Fatalf("isolated %+v", isolated)
	}

	expectProblem(test, isolateError, solvers.DigestMismatch)

	left, listError := os.ReadDir(temporary)
	if listError != nil {
		test.Fatal(listError)
	}

	if len(left) != settings.EmptyLength {
		test.Fatalf("the failed copy left %v", left)
	}
}
