// Package solvers finds the solver binaries the plugin ships in its platform
// packages (@easter-proven-ts/<solver>-<platform>, optional dependencies of
// @easter-proven-ts/plugin) and verifies every file of them against the
// SHA-256 digests in binaries.json, which is compiled into the plugin. No
// plugin option, environment variable or PATH lookup chooses a binary, and a
// binary that is missing or differs from the pinned one is an error. The
// plugin runs a private copy of the verified files (Binary.Isolate), so a file
// of the package swapped after the check is never run.
package solvers

import (
	"crypto/sha256"
	_ "embed" // binaries.json is compiled into the plugin.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// Z3 is the name of the z3 solver in binaries.json and in its package names.
const Z3 = "z3"

// The npm packages the plugin resolves.
const (
	scope         = "@easter-proven-ts"
	pluginPackage = scope + "/plugin"
	packageFile   = "package.json"
	nodeModules   = "node_modules"
)

//go:embed binaries.json
var pinnedBinaries []byte

// File is one file of a platform package: its name in the wheel the package
// is built from, its path in the package and its SHA-256 digest.
type File struct {
	Member string `json:"member"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Platform is the platform package of a solver for one platform: the wheel it
// is built from (scripts/build-solver-packages.mjs), the executable and every
// file the plugin verifies.
type Platform struct {
	Wheel       string `json:"wheel"`
	WheelSHA256 string `json:"wheelSha256"`
	Executable  string `json:"executable"`
	Files       []File `json:"files"`
}

// Solver is a pinned solver release and its platform packages, keyed by the
// npm name of the platform (linux-x64).
type Solver struct {
	Platforms map[string]Platform `json:"platforms"`
	Version   string              `json:"version"`
	Release   string              `json:"release"`
}

// Pinned returns every pinned solver, keyed by its name.
func Pinned() (map[string]Solver, error) {
	var pinned map[string]Solver

	parseError := json.Unmarshal(pinnedBinaries, &pinned)
	if parseError != nil {
		return nil, fmt.Errorf("binaries.json is not valid: %w", parseError)
	}

	return pinned, nil
}

// NpmPlatform names a platform as the os and cpu fields of an npm package do
// (linux-x64), from its Go names (linux, amd64).
func NpmPlatform(goOperatingSystem, goArchitecture string) (string, bool) {
	operatingSystems := map[string]string{"linux": "linux", "darwin": "darwin", "windows": "win32"}
	architectures := map[string]string{"amd64": "x64", "arm64": "arm64"}

	operatingSystem, operatingSystemFound := operatingSystems[goOperatingSystem]
	architecture, architectureFound := architectures[goArchitecture]

	return operatingSystem + "-" + architecture, operatingSystemFound && architectureFound
}

// PackageName is the npm name of the platform package of a solver.
func PackageName(solver, platform string) string { return scope + "/" + solver + "-" + platform }

// Problem is why the plugin cannot use a solver binary.
type Problem int

// The problems of a solver binary.
const (
	// UnsupportedPlatform: no binary is pinned for the running platform.
	UnsupportedPlatform Problem = iota
	// PackageNotFound: no node_modules directory holds the package.
	PackageNotFound
	// FileUnreadable: a file of the platform package cannot be read.
	FileUnreadable
	// DigestMismatch: a file of the platform package is not the pinned one.
	DigestMismatch
)

// BinaryError reports a solver binary the plugin cannot use. Subject is the
// platform, the package or the file it is about, Package the platform package.
type BinaryError struct {
	Cause                                error
	Subject, Package, Expected, Searched string
	Found                                string
	Problem                              Problem
}

func (binaryError *BinaryError) Error() string {
	reinstall := ": reinstall " + binaryError.Package

	switch binaryError.Problem {
	case UnsupportedPlatform:
		return "no " + binaryError.Package + " binary is pinned for " + binaryError.Subject
	case PackageNotFound:
		return fmt.Sprintf(
			"the package %s is not installed (searched every node_modules directory from %s up): "+
				"install @easter-proven-ts/plugin with its optional dependencies",
			binaryError.Package,
			binaryError.Searched,
		)
	case FileUnreadable:
		return fmt.Sprintf("%s cannot be read (%v)%s", binaryError.Subject, binaryError.Cause, reinstall)
	case DigestMismatch:
		return fmt.Sprintf(
			"%s is not the file the plugin was built with: SHA-256 %s expected, %s found%s",
			binaryError.Subject,
			binaryError.Expected,
			binaryError.Found,
			reinstall,
		)
	}

	return "unusable solver binary " + binaryError.Subject
}

func (binaryError *BinaryError) Unwrap() error { return binaryError.Cause }

// Binary is a verified solver binary and the files it was verified with.
type Binary struct {
	// Digests maps the absolute path of every verified file to its SHA-256 digest.
	Digests map[string]string
	// RealPaths maps the absolute path of every verified file to its path
	// with every symbolic link resolved.
	RealPaths  map[string]string
	Executable string
	// packageName, relativeExecutable and files are what Isolate copies.
	packageName        string
	relativeExecutable string
	// privateDirectory holds the copy that Isolate made; it is empty for the
	// binary Locate returns.
	privateDirectory string
	files            []verifiedFile
}

// verifiedFile is a file of a platform package: its absolute path, its path in
// the package and its pinned SHA-256 digest.
type verifiedFile struct {
	path, relative, digest string
}

// Locate finds the platform package of solver for the running platform and
// verifies every file of it. The package is resolved as Node resolves a
// dependency of @easter-proven-ts/plugin, and the plugin package as Node
// resolves it from projectDirectory.
func Locate(solver, projectDirectory string) (*Binary, error) {
	pinned, pinnedError := Pinned()
	if pinnedError != nil {
		return nil, pinnedError
	}

	platformName, platformKnown := NpmPlatform(runtime.GOOS, runtime.GOARCH)
	platform, platformPinned := pinned[solver].Platforms[platformName]

	if !platformKnown || !platformPinned {
		return nil, &BinaryError{
			Cause: nil, Subject: runtime.GOOS + "/" + runtime.GOARCH, Package: solver, Expected: "", Searched: "",
			Found: "", Problem: UnsupportedPlatform,
		}
	}

	pluginDirectory, pluginError := resolvePackage(projectDirectory, pluginPackage)
	if pluginError != nil {
		return nil, pluginError
	}

	packageName := PackageName(solver, platformName)

	packageDirectory, packageError := resolvePackage(pluginDirectory, packageName)
	if packageError != nil {
		return nil, packageError
	}

	return verify(packageDirectory, packageName, &platform)
}

// resolvePackage returns the real directory of the package name that Node
// loads for a module in from: it looks in the node_modules directory of from
// and of every directory above it, and skips a directory that is itself named
// node_modules (Node.js documentation, Modules, "Loading from node_modules
// folders").
func resolvePackage(from, name string) (string, error) {
	directory := from
	for {
		found, isFound := packageIn(directory, name)
		if isFound {
			return found, nil
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			return "", &BinaryError{
				Cause: nil, Subject: name, Package: name, Expected: "", Searched: from, Found: "",
				Problem: PackageNotFound,
			}
		}

		directory = parent
	}
}

// packageIn returns the real directory of the package name in the
// node_modules directory of directory, when it holds one.
func packageIn(directory, name string) (string, bool) {
	if filepath.Base(directory) == nodeModules {
		return "", false
	}

	candidate := filepath.Join(directory, nodeModules, filepath.FromSlash(name))

	_, lookupError := os.Stat(filepath.Join(candidate, packageFile))
	if lookupError != nil {
		return "", false
	}

	resolved, linkError := filepath.EvalSymlinks(candidate)

	return resolved, linkError == nil
}

// verify checks the SHA-256 digest of every file of a platform package.
func verify(packageDirectory, packageName string, platform *Platform) (*Binary, error) {
	binary := &Binary{
		Digests:            make(map[string]string, len(platform.Files)),
		RealPaths:          make(map[string]string, len(platform.Files)),
		Executable:         filepath.Join(packageDirectory, filepath.FromSlash(platform.Executable)),
		packageName:        packageName,
		relativeExecutable: filepath.FromSlash(platform.Executable),
		privateDirectory:   "",
		files:              make([]verifiedFile, emptyLength, len(platform.Files)),
	}

	for _, file := range platform.Files {
		path := filepath.Join(packageDirectory, filepath.FromSlash(file.Path))

		found, digestError := digestOf(path)
		if digestError != nil {
			return nil, &BinaryError{
				Cause: digestError, Subject: path, Package: packageName, Expected: file.SHA256, Searched: "", Found: "",
				Problem: FileUnreadable,
			}
		}

		if found != file.SHA256 {
			return nil, &BinaryError{
				Cause: nil, Subject: path, Package: packageName, Expected: file.SHA256, Searched: "", Found: found,
				Problem: DigestMismatch,
			}
		}

		resolved, linkError := filepath.EvalSymlinks(path)
		if linkError != nil {
			return nil, &BinaryError{
				Cause: linkError, Subject: path, Package: packageName, Expected: file.SHA256, Searched: "", Found: "",
				Problem: FileUnreadable,
			}
		}

		binary.Digests[path] = found
		binary.RealPaths[path] = resolved
		binary.files = append(binary.files, verifiedFile{
			path: path, relative: filepath.FromSlash(file.Path), digest: file.SHA256,
		})
	}

	return binary, nil
}

// digestOf is the SHA-256 digest of a file in hexadecimal. The file is read
// in a stream, so a binary of tens of megabytes is never held in memory.
func digestOf(path string) (string, error) {
	file, openError := os.Open(path) //nolint:gosec // the path is a file of the pinned package, from binaries.json
	if openError != nil {
		return "", fmt.Errorf("opening it failed: %w", openError)
	}

	hash := sha256.New()
	_, copyError := io.Copy(hash, file)
	closeError := file.Close()

	if copyError != nil {
		return "", fmt.Errorf("reading it failed: %w", copyError)
	}

	if closeError != nil {
		return "", fmt.Errorf("closing it failed: %w", closeError)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// The permissions of the private copy: only the user who runs the plugin can
// open the directory and the files, and only the executable can be run.
const (
	privateDirectoryMode  = 0o700
	privateFileMode       = 0o600
	privateExecutableMode = 0o700
	// privateDirectoryPrefix starts the name of the private directory in the
	// temporary directory of the system.
	privateDirectoryPrefix = "easter-proven-ts-solver-"
)

// emptyLength is the length of an empty slice.
const emptyLength = 0

// Isolate copies every verified file of binary into a new directory that only
// the user who runs the plugin can open, and checks the SHA-256 digest of the
// bytes it writes, as it writes them, against the pinned digest. It returns
// the copy: its Executable is the program the plugin runs, its Digests and
// RealPaths still name the files of the package, and Remove deletes it. A file
// of the package swapped after Locate checked it is either caught here,
// because the bytes copied are the bytes hashed, or never read, because the
// copy was made before the swap. Files are streamed, never held in memory.
func (binary *Binary) Isolate() (*Binary, error) {
	directory, directoryError := os.MkdirTemp("", privateDirectoryPrefix)
	if directoryError != nil {
		return nil, fmt.Errorf("creating the private directory of the solver failed: %w", directoryError)
	}

	isolated := *binary
	isolated.Executable = filepath.Join(directory, binary.relativeExecutable)
	isolated.privateDirectory = directory

	for _, file := range binary.files {
		copyError := binary.copyVerified(file, directory)
		if copyError != nil {
			return nil, errors.Join(copyError, isolated.Remove())
		}
	}

	return &isolated, nil
}

// Remove deletes the copy Isolate made; it does nothing for the binary Locate
// returns, whose files belong to the package.
func (binary *Binary) Remove() error {
	if binary.privateDirectory == "" {
		return nil
	}

	removeError := os.RemoveAll(binary.privateDirectory)
	if removeError != nil {
		return fmt.Errorf("removing the private copy of the solver failed: %w", removeError)
	}

	return nil
}

// copyVerified copies one file into directory, at its path in the package,
// and fails when the bytes written are not the pinned ones.
func (binary *Binary) copyVerified(file verifiedFile, directory string) error {
	target := filepath.Join(directory, file.relative)

	makeError := os.MkdirAll(filepath.Dir(target), privateDirectoryMode)
	if makeError != nil {
		return binary.unreadable(file, makeError)
	}

	mode := os.FileMode(privateFileMode)
	if file.relative == binary.relativeExecutable {
		mode = privateExecutableMode
	}

	found, copyError := copyHashed(file.path, target, mode)
	if copyError != nil {
		return binary.unreadable(file, copyError)
	}

	if found != file.digest {
		return &BinaryError{
			Cause: nil, Subject: file.path, Package: binary.packageName, Expected: file.digest, Searched: "",
			Found: found, Problem: DigestMismatch,
		}
	}

	return nil
}

// unreadable reports a file of the package that could not be copied.
func (binary *Binary) unreadable(file verifiedFile, cause error) error {
	return &BinaryError{
		Cause: cause, Subject: file.path, Package: binary.packageName, Expected: file.digest, Searched: "",
		Found: "", Problem: FileUnreadable,
	}
}

// copyHashed copies source to a new file target with mode, which must not
// exist, and returns the SHA-256 digest of the bytes written, in hexadecimal.
func copyHashed(source, target string, mode os.FileMode) (string, error) {
	input, openError := os.Open(source) //nolint:gosec // the path is a file of the pinned package, from binaries.json
	if openError != nil {
		return "", fmt.Errorf("opening it failed: %w", openError)
	}

	output, createError := os.OpenFile( //nolint:gosec // the path is in the private directory the plugin created
		target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode,
	)
	if createError != nil {
		return "", errors.Join(fmt.Errorf("creating the copy failed: %w", createError), input.Close())
	}

	hash := sha256.New()
	_, copyError := io.Copy(io.MultiWriter(output, hash), input)
	closeError := errors.Join(output.Close(), input.Close())

	if copyError != nil {
		return "", fmt.Errorf("copying it failed: %w", copyError)
	}

	if closeError != nil {
		return "", fmt.Errorf("closing it failed: %w", closeError)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}
