package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// bundledPrefix starts the name of each file that is compiled into TypeScript
// itself. No file on a disk has such a name.
const bundledPrefix = "bundled:"

// isStandardLibraryFile reports whether file is one of the lib.*.d.ts files
// that are compiled into TypeScript. A file of the project with such a name
// is not one.
func isStandardLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && file.IsDeclarationFile && strings.HasPrefix(string(file.FileName()), bundledPrefix)
}

// libraryDigests are the digests of the files of the library by their names.
func libraryDigests() map[string]string {
	return map[string]string{
		"index.d.ts":    settings.LibraryIndexDigest,
		"internal.d.ts": settings.LibraryInternalDigest,
	}
}

// LibraryDigest is the SHA-256 digest of the text of a file of the library.
func LibraryDigest(text string) string {
	digest := sha256.Sum256([]byte(text))

	return hex.EncodeToString(digest[:])
}

// isLibraryFile reports whether file is a file of the library this plugin was
// built with. Its content decides, not its place: the library may be a
// symbolic link, a package of a workspace or a copy, but a file with other
// contracts is not the library, whatever its package.json says.
func (analyzer *Analyzer) isLibraryFile(file *shimast.SourceFile) bool {
	if file == nil || !file.IsDeclarationFile {
		return false
	}

	expected, named := libraryDigests()[filepath.Base(string(file.FileName()))]
	if !named {
		return false
	}

	if known, found := analyzer.libraryFiles[file]; found {
		return known
	}

	analyzer.libraryFiles[file] = LibraryDigest(file.Text()) == expected

	return analyzer.libraryFiles[file]
}

// isJavaScriptFile reports whether file is written in JavaScript.
func isJavaScriptFile(file *shimast.SourceFile) bool {
	return file.ScriptKind == shimcore.ScriptKindJS || file.ScriptKind == shimcore.ScriptKindJSX
}

// isProjectFile reports whether the plugin analyses file.
func (analyzer *Analyzer) isProjectFile(file *shimast.SourceFile) bool {
	return isAnalysed(analyzer.program, analyzer.options, file)
}

// isAnalysed reports whether the plugin analyses file: every source of the
// program that is no declaration file. A folder named node_modules hides no
// source, because a project can have one of its own. Only two kinds of files
// under it are left out: those of an excluded package, and the JavaScript of
// an installed package, which TypeScript reads for its types and never writes.
func isAnalysed(program *driver.Program, options configuration.Options, file *shimast.SourceFile) bool {
	if file == nil || file.IsDeclarationFile {
		return false
	}

	packageName, installed := installedPackage(string(file.FileName()))
	if !installed {
		return true
	}

	return !options.Excluded(packageName) &&
		(!isJavaScriptFile(file) || !program.TSProgram.IsSourceFileFromExternalLibrary(file))
}
