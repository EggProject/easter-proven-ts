package analyze

import (
	"context"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScriptDiagnostics returns the errors of TypeScript, also those a project
// can hide in the files the plugin analyses and in the declaration files of
// the project: under the comments @ts-ignore, @ts-expect-error and
// @ts-nocheck, under "noCheck", "skipLibCheck", with "listFilesOnly", without
// "noUncheckedSideEffectImports", and in the source of a project under
// "references". A hidden error makes a proof false: a field that is proven to
// keep its value because it is readonly is written after all. Only a hidden
// error that makes no proof false stays hidden (isHarmless), and one in a file
// that does not belong to the project, because the project cannot repair it. It
// has to be called before Run.
func (analyzer *Analyzer) TypeScriptDiagnostics() []driver.Diagnostic {
	skipped := analyzer.skippedJavaScript()
	hideAgain := analyzer.revealErrors()

	// TypeScript checks the whole program before anything else queries types: a
	// type query first leaves the checker without the JSX namespace of .tsx
	// files (tests/fixtures/jsx-diagnostics-order).
	found := analyzer.withoutSkippedJavaScript(analyzer.program.Diagnostics(), skipped)
	referenced := analyzer.referencedDiagnostics(found)
	unnamed := analyzer.errorsAtImportsWithoutNames(slices.Concat(found, referenced))

	hideAgain()

	reported := slices.Concat(analyzer.withoutForeignDeclarations(found), referenced, unnamed)

	for _, file := range analyzer.filesToAskAgain(reported) {
		shown := typeScriptDiagnostics(analyzer.program.TSProgram.GetSemanticDiagnostics(context.Background(), file))
		harmless := analyzer.hiddenHarmlessErrors(file, shown)

		reported = append(slices.DeleteFunc(reported, func(one driver.Diagnostic) bool {
			return containsError(harmless, &one)
		}), unusedExpectations(shown)...)
	}

	leftOver := slices.ContainsFunc(reported, func(one driver.Diagnostic) bool { return containsError(found, &one) })

	if !leftOver {
		reported = append(reported, analyzer.withoutForeignDeclarations(analyzer.declarationErrors())...)
	}

	return reported
}

// skippedJavaScript returns the JavaScript that does not belong to the project
// and that TypeScript leaves out because of an option of the project.
func (analyzer *Analyzer) skippedJavaScript() []*shimast.SourceFile {
	var files []*shimast.SourceFile

	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if isJavaScriptFile(file) && !analyzer.projectFiles.has(file) && analyzer.isSkipped(file) {
			files = append(files, file)
		}
	}

	return files
}

// isSkipped reports whether TypeScript leaves out a file when it checks types.
func (analyzer *Analyzer) isSkipped(file *shimast.SourceFile) bool {
	program := analyzer.program.TSProgram

	return program.Options().ListFilesOnly.IsTrue() || program.SkipTypeChecking(file, false)
}

// withoutSkippedJavaScript leaves out the errors in the types of JavaScript that
// TypeScript would have left out. TypeScript reports a syntax error in it with
// every option.
func (analyzer *Analyzer) withoutSkippedJavaScript(
	found []driver.Diagnostic,
	skipped []*shimast.SourceFile,
) []driver.Diagnostic {
	program := analyzer.program.TSProgram

	for _, file := range skipped {
		if !hasErrorIn(found, file) {
			continue
		}

		syntax := typeScriptDiagnostics(program.GetSyntacticDiagnostics(context.Background(), file))
		types := typeScriptDiagnostics(program.GetSemanticDiagnostics(context.Background(), file))
		found = slices.DeleteFunc(found, func(one driver.Diagnostic) bool {
			return containsError(types, &one) && !containsError(syntax, &one)
		})
	}

	return found
}

// errorsAtImportsWithoutNames returns the errors that TypeScript finds in the
// files of the project only with "noUncheckedSideEffectImports", when the
// project has turned the option off. A checker keeps what it has found, so a new
// one looks again. The files that do not belong to the project keep the option.
func (analyzer *Analyzer) errorsAtImportsWithoutNames(known []driver.Diagnostic) []driver.Diagnostic {
	program := analyzer.program.TSProgram
	compilerOptions := program.Options()

	if !compilerOptions.NoUncheckedSideEffectImports.IsFalse() {
		return nil
	}

	compilerOptions.NoUncheckedSideEffectImports = shimcore.TSTrue
	defer func() { compilerOptions.NoUncheckedSideEffectImports = shimcore.TSFalse }()

	var hidden []*shimast.Diagnostic

	checker, _ := shimchecker.NewChecker(program, nil)

	for _, file := range program.SourceFiles() {
		if analyzer.projectFiles.has(file) && analyzer.hasCheckedTypes(file) {
			hidden = append(hidden, checker.GetDiagnostics(context.Background(), file)...)
		}
	}

	hidden = slices.DeleteFunc(hidden, func(one *shimast.Diagnostic) bool { return !isAtImportWithoutNames(one) })

	return slices.DeleteFunc(typeScriptDiagnostics(hidden), func(one driver.Diagnostic) bool {
		return containsError(known, &one)
	})
}

// isAtImportWithoutNames reports whether an error stands at an import such as
// import "./styles.css".
func isAtImportWithoutNames(found *shimast.Diagnostic) bool {
	node := shimast.GetNodeAtPosition(found.File(), found.Pos(), false)

	return node.Kind == shimast.KindImportDeclaration && node.ImportClause() == nil
}

// withoutForeignDeclarations leaves out the errors of the declaration files that
// TypeScript would write for the files that do not belong to the project, when
// "listFilesOnly" keeps it from looking for them. The comment @ts-nocheck, which
// revealErrors gives such a file, does not hide them.
func (analyzer *Analyzer) withoutForeignDeclarations(reported []driver.Diagnostic) []driver.Diagnostic {
	program := analyzer.program.TSProgram
	if !program.Options().ListFilesOnly.IsTrue() {
		return reported
	}

	for _, file := range program.SourceFiles() {
		if !analyzer.projectFiles.has(file) && hasErrorIn(reported, file) {
			hidden := typeScriptDiagnostics(program.GetDeclarationDiagnostics(context.Background(), file))
			reported = slices.DeleteFunc(reported, func(one driver.Diagnostic) bool {
				return containsError(hidden, &one)
			})
		}
	}

	return reported
}

// hasErrorIn reports whether one of the errors stands in a file.
func hasErrorIn(reported []driver.Diagnostic, file *shimast.SourceFile) bool {
	return slices.ContainsFunc(reported, func(one driver.Diagnostic) bool {
		return one.File == string(file.FileName())
	})
}

// declarationErrors returns the errors of the declaration files that TypeScript
// would write, for a run that writes none: with "noEmit", or in ttsc check. In
// ttsc check TypeScript does not look for them by itself, and with "noEmit" it
// looks only when it has found no other error, so it has not looked when it
// found one that stays hidden. ttsc build needs no search: its emit reports them,
// or another error. The command of the bundlers writes no declaration file.
func (analyzer *Analyzer) declarationErrors() []driver.Diagnostic {
	options := analyzer.program.TSProgram.Options()
	writes := analyzer.runtimeChecks && !options.NoEmit.IsTrue()

	if writes || !options.GetEmitDeclarations() {
		return nil
	}

	return typeScriptDiagnostics(analyzer.program.TSProgram.GetDeclarationDiagnostics(context.Background(), nil))
}

// filesToAskAgain returns the files of the project that TypeScript is asked for
// once more when the comments and options have their effect again: those with a
// reported error, which it may leave out, and those with a comment
// @ts-expect-error, which it may find unused.
func (analyzer *Analyzer) filesToAskAgain(reported []driver.Diagnostic) []*shimast.SourceFile {
	var files []*shimast.SourceFile

	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if analyzer.projectFiles.has(file) && (expectsError(file) || hasErrorIn(reported, file)) {
			files = append(files, file)
		}
	}

	return files
}

// hiddenHarmlessErrors returns the errors of a file that make no proof false
// and that TypeScript itself leaves out of the errors it shows.
func (analyzer *Analyzer) hiddenHarmlessErrors(
	file *shimast.SourceFile,
	shown []driver.Diagnostic,
) []driver.Diagnostic {
	found := analyzer.errorsOf([]*shimast.SourceFile{file})
	harmless := slices.DeleteFunc(found, func(one *shimast.Diagnostic) bool { return !analyzer.isHarmless(one) })

	return slices.DeleteFunc(typeScriptDiagnostics(harmless), func(one driver.Diagnostic) bool {
		return containsError(shown, &one)
	})
}

// unusedExpectedError is the code of the error TypeScript reports for a comment
// @ts-expect-error above a line without an error.
const unusedExpectedError = 2578

// unusedExpectations returns the errors for a comment @ts-expect-error above a
// line without an error: such a comment says that right code is wrong.
func unusedExpectations(shown []driver.Diagnostic) []driver.Diagnostic {
	var unused []driver.Diagnostic

	for _, one := range shown {
		if one.Code == unusedExpectedError {
			unused = append(unused, one)
		}
	}

	return unused
}

// expectsError reports whether a file has a comment @ts-expect-error.
func expectsError(file *shimast.SourceFile) bool {
	return slices.ContainsFunc(file.CommentDirectives, func(comment shimast.CommentDirective) bool {
		return comment.Kind == shimast.CommentDirectiveKindExpectError
	})
}

// isHarmless reports whether an error makes no proof false. An unused name or
// label, the unused left side of a comma operator and code that nothing reaches
// do not, and some errors of a declaration file do not.
func (analyzer *Analyzer) isHarmless(found *shimast.Diagnostic) bool {
	if found.ReportsUnnecessary() {
		return true
	}

	file := found.File()

	return file != nil && file.IsDeclarationFile &&
		(givesNothing(found) || analyzer.describedFile(file, file) != "" && isInValue(found))
}

// givesNothing reports whether an error of a declaration file gives its author
// nothing that right code does not give. The reason stands at each code.
func givesNothing(found *shimast.Diagnostic) bool {
	switch found.Code() {
	case settings.UnknownNamespace, settings.MisspelledNamespace,
		settings.StatementInDeclarations, settings.UnprovenKey:
		return true
	case settings.ExportInAugmentation:
		statement := shimast.GetNodeAtPosition(found.File(), found.Pos(), false)

		return statement.Kind == shimast.KindExportDeclaration && statement.IsTypeOnly()
	default:
		return false
	}
}

// isInValue reports whether an error stands in a value that a file declares.
// In a declaration file for another kind of file, such as
// styles.module.css.d.ts, only plain data is believed, and what is not
// understood is not proven (isPlainDataValue). Tools write such files in a form
// TypeScript refuses, and add the comment that hides it. A type in such a file
// is used like any other, so its errors count.
func isInValue(found *shimast.Diagnostic) bool {
	return slices.ContainsFunc(found.File().Statements.Nodes, func(statement *shimast.Node) bool {
		return statement.Pos() <= found.Pos() && found.Pos() < statement.End() &&
			slices.Contains([]shimast.Kind{
				shimast.KindVariableStatement, shimast.KindFunctionDeclaration, shimast.KindExportAssignment,
			}, statement.Kind)
	})
}

// containsError reports whether a list has an error with the same place and
// text.
func containsError(list []driver.Diagnostic, one *driver.Diagnostic) bool {
	return slices.ContainsFunc(list, func(known driver.Diagnostic) bool {
		return known.File == one.File && known.Line == one.Line && known.Column == one.Column &&
			known.Message == one.Message
	})
}

// revealErrors takes the effect from the comments and options that hide
// errors. The function it returns gives the effect back, except to "noCheck":
// ttsc gives the plugin that option when it builds a dependency from its
// sources or has checked the program already, and TypeScript looks at it also
// while it finds the types.
func (analyzer *Analyzer) revealErrors() func() {
	program := analyzer.program.TSProgram
	compilerOptions := program.Options()
	skipLibrary, skipStandardLibrary := compilerOptions.SkipLibCheck, compilerOptions.SkipDefaultLibCheck
	onlyList := compilerOptions.ListFilesOnly

	var restore []func()

	for _, file := range program.SourceFiles() {
		if analyzer.projectFiles.has(file) {
			restore = append(restore, revealErrorsOf(file))
		} else if !isJavaScriptFile(file) && analyzer.isSkipped(file) {
			// The options below hold for every file at once. A file of somebody else
			// that TypeScript would leave out gets what @ts-nocheck gives a file, so
			// installed packages cost no time and report nothing. JavaScript does not:
			// TypeScript finds other syntax errors in JavaScript it does not check.
			restore = append(restore, leaveOut(file))
		}
	}

	compilerOptions.NoCheck = shimcore.TSFalse
	compilerOptions.SkipLibCheck = shimcore.TSFalse
	compilerOptions.SkipDefaultLibCheck = shimcore.TSFalse
	compilerOptions.ListFilesOnly = shimcore.TSFalse

	return func() {
		compilerOptions.SkipLibCheck = skipLibrary
		compilerOptions.SkipDefaultLibCheck = skipStandardLibrary
		compilerOptions.ListFilesOnly = onlyList

		for _, restoreFile := range restore {
			restoreFile()
		}
	}
}

// leaveOut gives a file what @ts-nocheck gives it. The function it returns takes it
// away: the build writes JavaScript from a second program that has the same files.
func leaveOut(file *shimast.SourceFile) func() {
	checked := file.CheckJsDirective
	file.CheckJsDirective = new(shimast.CheckJsDirective)

	return func() { file.CheckJsDirective = checked }
}

// revealErrorsOf takes the effect from the comments of a file that hide
// errors, and from the ranges in which a content mapper hides them: an empty
// range hides nothing. The function it returns gives the effect back.
func revealErrorsOf(file *shimast.SourceFile) func() {
	comments, checked := file.CommentDirectives, file.CheckJsDirective
	ranges := slices.Clone(file.DiagnosticDirectives())

	file.CommentDirectives = nil

	clear(file.DiagnosticDirectives())

	if file.CheckJsDirective != nil && !file.CheckJsDirective.Enabled {
		file.CheckJsDirective = nil
	}

	return func() {
		file.CommentDirectives, file.CheckJsDirective = comments, checked
		copy(file.DiagnosticDirectives(), ranges)
	}
}
