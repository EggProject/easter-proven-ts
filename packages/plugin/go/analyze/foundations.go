package analyze

import (
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proofs rest on what TypeScript checks: that a string is not null, that
// nothing writes to a readonly field, that a declaration belongs to the code
// it describes. This file refuses a project that takes one of these
// foundations away.

// RevealErrors makes TypeScript report the errors a project can hide: those
// under the comments @ts-ignore, @ts-expect-error and @ts-nocheck, in the files
// the plugin analyses and in the declaration files of the project, and those
// of its declaration files under "skipLibCheck". A hidden error makes a proof
// false: a field that is proven to keep its value because it is readonly is
// written after all. It has to run before the program is checked.
func RevealErrors(program *driver.Program, options configuration.Options) {
	own := ownDeclarations(program, options)

	for _, file := range program.TSProgram.SourceFiles() {
		if own[file] || isAnalysed(program, options, file) {
			revealErrorsOf(file)
		} else if file.IsDeclarationFile && program.TSProgram.SkipTypeChecking(file, true) {
			// The two options below hold for every declaration file at once. The
			// others that TypeScript would leave out get what @ts-nocheck gives a
			// file, so installed declarations cost no time and report nothing.
			file.CheckJsDirective = new(shimast.CheckJsDirective)
		}
	}

	compilerOptions := program.TSProgram.Options()
	compilerOptions.SkipLibCheck = shimcore.TSFalse
	compilerOptions.SkipDefaultLibCheck = shimcore.TSFalse
}

// revealErrorsOf takes the effect from the comments of a file that hide errors.
func revealErrorsOf(file *shimast.SourceFile) {
	file.CommentDirectives = nil

	if file.CheckJsDirective != nil && !file.CheckJsDirective.Enabled {
		file.CheckJsDirective = nil
	}
}

// reportProgram reports a CP900 diagnostic that belongs to no file.
func (analyzer *Analyzer) reportProgram(message string) {
	analyzer.diagnostics = append(analyzer.diagnostics, ConfigurationDiagnostic(message))
}

// ConfigurationDiagnostic is a CP900 diagnostic that belongs to no file.
func ConfigurationDiagnostic(message string) driver.Diagnostic {
	var reported driver.Diagnostic

	reported.Code = int32(diagnostic.Configuration)
	reported.Message = diagnostic.Message(diagnostic.Configuration, message)
	reported.Severity = driver.SeverityError

	return reported
}

// checkCompilerOptions reports the TypeScript options of the project that
// switch off a check the proofs rely on: the options that "strict" turns on,
// and "noCheck".
func (analyzer *Analyzer) checkCompilerOptions() {
	options := analyzer.program.TSProgram.Options()

	var disabled []string

	for name, enabled := range map[string]bool{
		"noImplicitAny":                options.GetStrictOptionValue(options.NoImplicitAny),
		"noImplicitThis":               options.GetStrictOptionValue(options.NoImplicitThis),
		"strictBindCallApply":          options.GetStrictOptionValue(options.StrictBindCallApply),
		"strictBuiltinIteratorReturn":  options.GetStrictOptionValue(options.StrictBuiltinIteratorReturn),
		"strictFunctionTypes":          options.GetStrictOptionValue(options.StrictFunctionTypes),
		"strictNullChecks":             options.GetStrictOptionValue(options.StrictNullChecks),
		"strictPropertyInitialization": options.GetStrictOptionValue(options.StrictPropertyInitialization),
		"useUnknownInCatchVariables":   options.GetStrictOptionValue(options.UseUnknownInCatchVariables),
	} {
		if !enabled {
			disabled = append(disabled, name)
		}
	}

	if len(disabled) > settings.EmptyLength {
		slices.Sort(disabled)
		analyzer.reportProgram(fmt.Sprintf(
			"the TypeScript configuration switches off %s; the proofs rely on what TypeScript checks with "+
				"these options, so set \"strict\": true and remove what overrides it",
			strings.Join(disabled, ", "),
		))
	}

	if options.NoCheck.IsTrue() {
		analyzer.reportProgram(
			"the TypeScript configuration sets \"noCheck\": true, so TypeScript reports no type error; " +
				"the proofs rely on its checks, so remove the option",
		)
	}
}

// checkJavaScript reports a JavaScript source TypeScript does not check: it
// is compiled into the output, and its type errors stay hidden.
func (analyzer *Analyzer) checkJavaScript(file *shimast.SourceFile) {
	options := analyzer.program.TSProgram.Options()

	checked := options.CheckJs.IsTrue() ||
		file.CheckJsDirective != nil && file.CheckJsDirective.Enabled
	if checked || !isJavaScriptFile(file) {
		return
	}

	reported := file.AsNode()
	if len(file.Statements.Nodes) > settings.EmptyLength {
		reported = file.Statements.Nodes[settings.FirstElement]
	}

	analyzer.report(
		file,
		reported,
		diagnostic.Configuration,
		"TypeScript does not check the types of this JavaScript file; the proofs rely on its checks, "+
			"so set \"checkJs\": true or write the file in TypeScript",
	)
}

// checkLibrary reports each import of the library, in any file of the
// program, that finds something else: another version, a copy with other
// conditions, a file that "paths" names or a "declare module" of the project.
// The contracts of such a library check nothing. The files of the library are
// held to the same: the library is only whole with its own internal file.
func (analyzer *Analyzer) checkLibrary() {
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if isStandardLibraryFile(file) || analyzer.isExcludedFile(file) {
			continue
		}

		analyzer.checkLibraryImports(file)
	}
}

// checkLibraryImports checks the imports of one file, for checkLibrary.
func (analyzer *Analyzer) checkLibraryImports(file *shimast.SourceFile) {
	partOfLibrary := analyzer.isLibraryFile(file)

	for _, specifier := range file.Imports() {
		if partOfLibrary || namesLibrary(specifier.Text()) {
			analyzer.checkLibraryImport(file, specifier)
		}
	}
}

// isExcludedFile reports whether file belongs to an excluded package.
func (analyzer *Analyzer) isExcludedFile(file *shimast.SourceFile) bool {
	packageName, installed := installedPackage(string(file.FileName()))

	return installed && analyzer.options.Excluded(packageName)
}

// namesLibrary reports whether a module specifier names the library or a file
// in it.
func namesLibrary(specifier string) bool {
	return specifier == settings.LibraryPackage || strings.HasPrefix(specifier, settings.LibraryPackage+"/")
}

// checkLibraryImport reports a module specifier that has to find a file of
// the library and finds another one. TypeScript reports a specifier that
// finds nothing.
func (analyzer *Analyzer) checkLibraryImport(file *shimast.SourceFile, specifier *shimast.Node) {
	symbol := analyzer.checker.GetSymbolAtLocation(specifier)
	if symbol == nil {
		return
	}

	var found string

	for _, declaration := range symbol.Declarations() {
		declaring := sourceFileOf(declaration)
		if declaration.Kind == shimast.KindSourceFile && analyzer.isLibraryFile(declaring) {
			return
		}

		found = analyzer.relativeName(declaring)
	}

	analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
		"%q is declared in %s, which is not the library of this plugin, so its contracts would check nothing; "+
			"install %s %s, and remove the \"paths\" entry, the \"declare module\" or the copy that replaces it, "+
			"or name the installed package that brings its own copy in \"exclude\"",
		specifier.Text(),
		found,
		settings.LibraryPackage,
		settings.PluginVersion,
	))
}
