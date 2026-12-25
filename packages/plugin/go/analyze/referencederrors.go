package analyze

import (
	"context"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// referencedDiagnostics returns the errors in the source of a project under
// "references", without those in reported. TypeScript takes this source in
// place of the generated declarations, so the plugin analyses it, but
// TypeScript leaves its errors to a build of the other project, which nobody
// may ever run. They are found with the options of the project that is built.
func (analyzer *Analyzer) referencedDiagnostics(reported []driver.Diagnostic) []driver.Diagnostic {
	files := analyzer.referencedSources()
	if len(files) == settings.EmptyLength {
		return nil
	}

	var added []driver.Diagnostic

	for _, found := range typeScriptDiagnostics(analyzer.errorsOf(files)) {
		if !containsError(reported, &found) {
			added = append(added, found)
		}
	}

	return added
}

// referencedSources returns the files of projects under "references" that the
// plugin analyses or counts as declaration files of the project.
func (analyzer *Analyzer) referencedSources() []*shimast.SourceFile {
	var files []*shimast.SourceFile

	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if analyzer.program.TSProgram.IsSourceFromProjectReference(file.PathKey()) &&
			analyzer.projectFiles.has(file) && analyzer.hasCheckedTypes(file) {
			files = append(files, file)
		}
	}

	return files
}

// errorsOf asks the checker for the errors in files, and for those that belong
// to no file.
func (analyzer *Analyzer) errorsOf(files []*shimast.SourceFile) []*shimast.Diagnostic {
	var found []*shimast.Diagnostic

	for _, file := range files {
		found = append(found, file.BindDiagnostics()...)
		found = append(found, analyzer.checker.GetDiagnostics(context.Background(), file)...)
		found = append(found, file.JSDocDiagnostics()...)
	}

	found = append(found, analyzer.checker.GetGlobalDiagnostics()...)
	found = shimcompiler.FilterNoEmitSemanticDiagnostics(found, analyzer.program.TSProgram.Options())

	return shimcompiler.SortAndDeduplicateDiagnostics(found)
}

// typeScriptDiagnostics converts errors of TypeScript.
func typeScriptDiagnostics(found []*shimast.Diagnostic) []driver.Diagnostic {
	converted := make([]driver.Diagnostic, settings.EmptyLength, len(found))
	for _, one := range found {
		converted = append(converted, typeScriptDiagnostic(one))
	}

	return converted
}

// typeScriptDiagnostic converts an error of TypeScript, which can belong to no
// file.
func typeScriptDiagnostic(found *shimast.Diagnostic) driver.Diagnostic {
	if found.File() != nil {
		return driver.NewLintDiagnostic(
			found.File(), found.Pos(), found.End(), found.Code(), driver.SeverityError, found.String(),
		)
	}

	var converted driver.Diagnostic

	converted.Code = found.Code()
	converted.Message = found.String()
	converted.Severity = driver.SeverityError

	return converted
}
