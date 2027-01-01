package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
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

// isStandardDeclaration reports whether a declaration is one of the standard library. The types of
// Node.js and of Bun declare structuredClone for a project without those of the browsers. It is the
// same function (https://nodejs.org/api/globals.html#structuredclonevalue-options).
func isStandardDeclaration(declaration *shimast.Node) bool {
	file := sourceFileOf(declaration)
	if file == nil || isStandardLibraryFile(file) {
		return file != nil
	}

	if declaration.Kind != shimast.KindFunctionDeclaration || nameOfMember(declaration) != cloneFunction ||
		!isGlobalScope(declaration.Parent) {
		return false
	}

	name, _ := installedPackage(string(file.FileName()))

	return slices.Contains(typesOfRunners(), name)
}

const (
	// moduleDeclarations ends the name of the declarations of an ES module.
	moduleDeclarations = ".d.mts"
	// internalDeclarations is the file from which the other declarations of the library
	// take what makes a condition.
	internalDeclarations = "internal.d.ts"
)

// libraryDigests are the digests of the declarations of the library by their names.
// Those of the ES module and of the CommonJS module have the same text.
func libraryDigests() map[string]string {
	return map[string]string{
		"index.d.ts":                   settings.LibraryIndexDigest,
		indexName + moduleDeclarations: settings.LibraryIndexDigest,
		internalDeclarations:           settings.LibraryInternalDigest,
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
	return analyzer.projectFiles.sources[file]
}

// mayRead reports whether checkEncodings and checkFieldNames look into a file.
// exclude is the way out for a package about which the plugin is wrong, so it
// hides their errors too, in every file of the package that is not analysed. The
// conditions declared there still apply to a write to one of its fields. The
// TypeScript source of a linked package outside node_modules is a file of the
// project, also when exclude names the package.
func (analyzer *Analyzer) mayRead(file *shimast.SourceFile) bool {
	return analyzer.isProjectFile(file) || !analyzer.isExcludedFile(file)
}

// isExcludedFile reports whether a file stands in an excluded package.
func (analyzer *Analyzer) isExcludedFile(file *shimast.SourceFile) bool {
	return !isStandardLibraryFile(file) && analyzer.projectFiles.exclusions.packageOf(file.FileName()) != ""
}

// checkEncodings reports a CP200 for every file in which invalidByte finds a
// byte that is not valid UTF-8. TypeScript keeps such a byte, and the program
// that runs has U+FFFD in its place, so a proof would be about another text.
func (analyzer *Analyzer) checkEncodings() {
	// All files of the program: SourceFiles leaves out the declaration files.
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if utf8.ValidString(file.Text()) {
			continue
		}

		if position, found := analyzer.invalidByte(file); found {
			analyzer.reportInvalidByte(file, position)
		}
	}
}

// invalidByte is the position of the first invalid byte of a file that counts,
// or false. The project can save its own files again, so they have to be valid
// as a whole. It cannot repair the comment of a package, and of a file outside
// the project only a string literal (a field name or a literal type) reaches a
// proof, so only there a byte counts, in the files that mayRead allows.
func (analyzer *Analyzer) invalidByte(file *shimast.SourceFile) (int, bool) {
	if analyzer.isProjectFile(file) {
		return firstInvalidByte(file.Text())
	}

	if !analyzer.mayRead(file) {
		return noPosition, false
	}

	return invalidLiteralByte(file.Text(), file.AsNode())
}

// invalidLiteralByte is the position of the first invalid byte in a string
// literal in node, or false.
func invalidLiteralByte(text string, node *shimast.Node) (int, bool) {
	if node.Kind == shimast.KindStringLiteral {
		start := skipTrivia(text, node.Pos())
		offset, found := firstInvalidByte(text[start:node.End()])

		return start + offset, found
	}

	position, found := noPosition, false

	node.ForEachChild(func(child *shimast.Node) bool {
		position, found = invalidLiteralByte(text, child)

		return found
	})

	return position, found
}

// firstInvalidByte is the position of the first byte of text that is not valid
// UTF-8, or false.
func firstInvalidByte(text string) (int, bool) {
	for position, character := range text {
		if character == utf8.RuneError && !strings.HasPrefix(text[position:], string(utf8.RuneError)) {
			return position, true
		}
	}

	return noPosition, false
}

// reportInvalidByte reports a CP200 for the byte at position.
func (analyzer *Analyzer) reportInvalidByte(file *shimast.SourceFile, position int) {
	report := diagnostic.UnprovenReport{
		Location:   analyzer.locationAt(file, position),
		Function:   moduleTopLevel,
		Obligation: "source text",
		Condition:  "valid UTF-8",
		Hypotheses: nil,
		Reason: fmt.Sprintf(
			"the byte 0x%02x is not valid UTF-8: the prover would read another text than the program that runs, "+
				"where it becomes U+FFFD",
			file.Text()[position],
		),
		Candidate: "",
		Suggestion: "save the file as UTF-8, and write a lone surrogate (half of a surrogate pair) as its escape, " +
			`such as \ud800`,
	}

	analyzer.diagnostics = append(analyzer.diagnostics, driver.NewLintDiagnostic(
		file, position, position+len("\xff"), int32(diagnostic.Unproven), driver.SeverityError, report.Format(),
	))
}
