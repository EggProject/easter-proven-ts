package analyze

import (
	"context"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScriptDiagnostics returns the errors of TypeScript, also those a project
// can hide in the files the plugin analyses and in the declaration files of
// the project: under the comments @ts-ignore, @ts-expect-error and
// @ts-nocheck, under "skipLibCheck", with "listFilesOnly", and in the source
// of a project under "references". A hidden error makes a proof false: a field
// that is proven to keep its value because it is readonly is written after
// all. Only a hidden error that makes no proof false stays hidden
// (isHarmless). It has to be called before Run.
func (analyzer *Analyzer) TypeScriptDiagnostics() []driver.Diagnostic {
	hideAgain := analyzer.revealErrors()

	// TypeScript checks the whole program before anything else queries types: a
	// type query first leaves the checker without the JSX namespace of .tsx
	// files (tests/fixtures/jsx-diagnostics-order).
	reported := analyzer.program.Diagnostics()
	reported = append(reported, analyzer.referencedDiagnostics(reported)...)

	if len(reported) == settings.EmptyLength {
		return nil
	}

	hideAgain()

	harmless := analyzer.hiddenHarmlessErrors(reported)

	return slices.DeleteFunc(reported, func(one driver.Diagnostic) bool { return containsError(harmless, &one) })
}

// hiddenHarmlessErrors returns the errors that make no proof false and that
// TypeScript itself leaves out, now that the comments and options have their
// effect again. It looks at the files of the project in which an error is
// reported.
func (analyzer *Analyzer) hiddenHarmlessErrors(reported []driver.Diagnostic) []driver.Diagnostic {
	var hidden []driver.Diagnostic

	program := analyzer.program.TSProgram

	for _, file := range program.SourceFiles() {
		if !analyzer.projectFiles.has(file) || !slices.ContainsFunc(reported, func(one driver.Diagnostic) bool {
			return one.File == string(file.FileName())
		}) {
			continue
		}

		shown := typeScriptDiagnostics(program.GetSemanticDiagnostics(context.Background(), file))
		found := analyzer.errorsOf([]*shimast.SourceFile{file})
		harmless := slices.DeleteFunc(found, func(one *shimast.Diagnostic) bool { return !analyzer.isHarmless(one) })

		hidden = append(hidden, slices.DeleteFunc(typeScriptDiagnostics(harmless), func(one driver.Diagnostic) bool {
			return containsError(shown, &one)
		})...)
	}

	return hidden
}

// isHarmless reports whether an error makes no proof false. An unused name
// does not. Neither does an error in a value that a declaration file for
// another kind of file declares, such as styles.module.css.d.ts: only plain
// data is believed there, and what is not understood is not proven
// (isPlainDataValue). Tools write such files in a form TypeScript refuses, and
// add the comment that hides it. A type in such a file is used like any other,
// so its errors count.
func (analyzer *Analyzer) isHarmless(found *shimast.Diagnostic) bool {
	if found.ReportsUnnecessary() || found.File() == nil {
		return found.ReportsUnnecessary()
	}

	return analyzer.isOfAnotherKind(found.File()) &&
		slices.ContainsFunc(found.File().Statements.Nodes, func(statement *shimast.Node) bool {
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
// errors. The function it returns gives the effect back.
func (analyzer *Analyzer) revealErrors() func() {
	program := analyzer.program.TSProgram
	compilerOptions := program.Options()
	skipLibrary, skipStandardLibrary := compilerOptions.SkipLibCheck, compilerOptions.SkipDefaultLibCheck
	onlyList := compilerOptions.ListFilesOnly

	var restore []func()

	for _, file := range program.SourceFiles() {
		if analyzer.projectFiles.has(file) {
			restore = append(restore, revealErrorsOf(file))
		} else if file.IsDeclarationFile && program.SkipTypeChecking(file, true) {
			// The two options below hold for every declaration file at once. The
			// others that TypeScript would leave out get what @ts-nocheck gives a
			// file, so installed declarations cost no time and report nothing.
			file.CheckJsDirective = new(shimast.CheckJsDirective)
		}
	}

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
