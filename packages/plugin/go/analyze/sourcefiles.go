package analyze

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isStandardLibraryFile reports whether file is one of TypeScript's lib.*.d.ts files.
func isStandardLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && file.IsDeclarationFile && strings.HasPrefix(filepath.Base(string(file.FileName())), "lib.")
}

func (analyzer *Analyzer) isLibraryFile(file *shimast.SourceFile) bool {
	return file != nil && analyzer.packageResolver.nameOf(string(file.FileName())) == settings.LibraryPackage
}

// packageDirectory is the part of a path that only the files of packages have.
const packageDirectory = "/node_modules/"

// isProjectFile reports whether file is application source: not a
// declaration file, not under node_modules and not the contract library.
func (analyzer *Analyzer) isProjectFile(file *shimast.SourceFile) bool {
	if file == nil || file.IsDeclarationFile {
		return false
	}

	name := filepath.ToSlash(string(file.FileName()))
	if strings.Contains(name, packageDirectory) || strings.HasPrefix(name, "bundled:") {
		return false
	}

	return !analyzer.isLibraryFile(file)
}

// mayRead reports whether checkEncodings and checkFieldNames look into a file.
// exclude is the way out for a package about which the plugin is wrong, so it
// hides their errors too, in the declaration files and in the files under
// node_modules of the package. The conditions declared there still apply to a
// write to one of its fields. The TypeScript source of a workspace package
// outside node_modules is a file of the project, also when exclude names the
// package.
func (analyzer *Analyzer) mayRead(file *shimast.SourceFile) bool {
	return analyzer.isProjectFile(file) || analyzer.excludedPackage(file.AsNode()) == ""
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
