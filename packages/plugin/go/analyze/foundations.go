package analyze

import (
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proofs rest on what TypeScript checks: that a string is not null, that
// nothing writes to a readonly field, that a declaration belongs to the code
// it describes. This file refuses a project that takes one of these
// foundations away.

// TypeScriptDiagnostics returns the errors of TypeScript, also those a project
// can hide in the files the plugin analyses and in the declaration files of
// the project: under the comments @ts-ignore, @ts-expect-error and
// @ts-nocheck, under "skipLibCheck", with "listFilesOnly", and in the source
// of a project under "references". A hidden error makes a proof false: a field
// that is proven to keep its value because it is readonly is written after
// all. It has to be called before Run.
func (analyzer *Analyzer) TypeScriptDiagnostics() []driver.Diagnostic {
	analyzer.revealErrors()

	// TypeScript checks the whole program before anything else queries types: a
	// type query first leaves the checker without the JSX namespace of .tsx
	// files (tests/fixtures/jsx-diagnostics-order).
	reported := analyzer.program.Diagnostics()

	return append(reported, analyzer.referencedDiagnostics(reported)...)
}

// revealErrors takes the effect from the comments and options that hide errors.
func (analyzer *Analyzer) revealErrors() {
	program := analyzer.program.TSProgram

	for _, file := range program.SourceFiles() {
		if analyzer.ownDeclarations[file] || analyzer.isProjectFile(file) {
			revealErrorsOf(file)
		} else if file.IsDeclarationFile && program.SkipTypeChecking(file, true) {
			// The two options below hold for every declaration file at once. The
			// others that TypeScript would leave out get what @ts-nocheck gives a
			// file, so installed declarations cost no time and report nothing.
			file.CheckJsDirective = new(shimast.CheckJsDirective)
		}
	}

	compilerOptions := program.Options()
	compilerOptions.SkipLibCheck = shimcore.TSFalse
	compilerOptions.SkipDefaultLibCheck = shimcore.TSFalse
	compilerOptions.ListFilesOnly = shimcore.TSFalse
}

// revealErrorsOf takes the effect from the comments of a file that hide
// errors, and from the ranges in which a content mapper hides them: an empty
// range hides nothing.
func revealErrorsOf(file *shimast.SourceFile) {
	file.CommentDirectives = nil

	clear(file.DiagnosticDirectives())

	if file.CheckJsDirective != nil && !file.CheckJsDirective.Enabled {
		file.CheckJsDirective = nil
	}
}

// hasCheckedTypes reports whether TypeScript checks the types in a file: not
// in JSON, and in JavaScript only when the project or the file asks for it.
func (analyzer *Analyzer) hasCheckedTypes(file *shimast.SourceFile) bool {
	if !isJavaScriptFile(file) {
		return file.ScriptKind != shimcore.ScriptKindJSON
	}

	options := analyzer.program.TSProgram.Options()

	return options.CheckJs.IsTrue() ||
		file.CheckJsDirective != nil && file.CheckJsDirective.Enabled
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

// checkMergedPackages reports each source that is missing in the program because
// TypeScript keeps one file for two packages with the same name and version:
// nobody proves it, and it can be the one that runs.
func (analyzer *Analyzer) checkMergedPackages() {
	program := analyzer.program.TSProgram

	for _, kept := range program.SourceFiles() {
		for _, missing := range program.GetRedirectTargets(kept.PathKey()) {
			if analyzer.needsProof(string(missing)) {
				analyzer.reportProgram(fmt.Sprintf(
					"%s is the source of a second copy of a package, and TypeScript reads only %s, so it is not "+
						"proven; remove one of the copies or set \"deduplicatePackages\": false",
					analyzer.relativePath(string(missing)),
					analyzer.relativeName(kept),
				))
			}
		}
	}
}

// needsProof reports whether a file that is missing in the program would be
// checked if it were there. The declaration files and the JavaScript of an
// installed package, and an excluded package, are not proven in either copy.
func (analyzer *Analyzer) needsProof(fileName string) bool {
	packageName, installed := installedPackage(fileName)

	return !installed ||
		!analyzer.options.Excluded(packageName) && shimtspath.HasImplementationTSFileExtension(fileName)
}

// checkJavaScript reports a JavaScript source TypeScript does not check: it
// is compiled into the output, and its type errors stay hidden.
func (analyzer *Analyzer) checkJavaScript(file *shimast.SourceFile) {
	if !isJavaScriptFile(file) || analyzer.hasCheckedTypes(file) {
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
