package analyze

import (
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proofs rest on what TypeScript checks: that a string is not null, that
// nothing writes to a readonly field, that a declaration belongs to the code
// it describes. This file refuses a project that takes one of these
// foundations away.

// RevealErrors takes the effect from the comments @ts-ignore,
// @ts-expect-error and @ts-nocheck in the files the plugin analyses, so that
// TypeScript reports each error they hide. A hidden error makes a proof
// false: a field that is proven to keep its value because it is readonly is
// written after all. It has to run before the program is checked.
func RevealErrors(program *driver.Program, options configuration.Options) {
	for _, file := range program.SourceFiles() {
		if !isAnalysed(program, options, file) {
			continue
		}

		file.CommentDirectives = nil

		if file.CheckJsDirective != nil && !file.CheckJsDirective.Enabled {
			file.CheckJsDirective = nil
		}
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
			"install %s %s, and remove the \"paths\" entry, the \"declare module\" or the copy that replaces it",
		specifier.Text(),
		found,
		settings.LibraryPackage,
		settings.PluginVersion,
	))
}

// checkDeclaredImports reports each import of a value from a declaration file
// of the project itself. Such a file describes JavaScript written by hand,
// and nothing compares the two: the JavaScript can do anything.
func (analyzer *Analyzer) checkDeclaredImports(file *shimast.SourceFile) {
	for _, specifier := range file.Imports() {
		if importsOnlyTypes(specifier) {
			continue
		}

		declaring := analyzer.ownDeclarationFile(file, specifier)
		if declaring == nil || !analyzer.exportsValue(declaring) {
			continue
		}

		analyzer.reportUnproven(file, specifier, &diagnostic.UnprovenReport{
			Location:   analyzer.location(file, specifier),
			Function:   moduleTopLevel,
			Obligation: "import of " + nodeText(file, specifier),
			Condition:  "the JavaScript does what " + analyzer.relativeName(declaring) + " declares",
			Reason: "unsupported construct: a declaration file of the project describes JavaScript " +
				"the prover does not read",
			Suggestion: "write the module in TypeScript, or use import type when only its types are needed",
			Candidate:  "",
			Hypotheses: nil,
		})
	}
}

// importsOnlyTypes reports whether a module specifier belongs to an import or
// export that is gone at run time: import type, export type or the type
// import("module").
func importsOnlyTypes(specifier *shimast.Node) bool {
	statement := specifier.Parent

	switch statement.Kind {
	case shimast.KindLiteralType:
		return true
	case shimast.KindExportDeclaration:
		return statement.IsTypeOnly()
	case shimast.KindImportDeclaration:
		return statement.ImportClause() != nil && statement.ImportClause().IsTypeOnly()
	default:
		return false
	}
}

// ownDeclarationFile returns the declaration file of the project that a
// module specifier finds, or nil. A file of an installed package, of the
// library or of a referenced project, whose declarations TypeScript writes
// from the source, is not one, and neither is a file of an excluded package,
// because what such a package returns is an unknown value. A declaration file
// for another kind of file, such as styles.d.css.ts, describes no JavaScript.
func (analyzer *Analyzer) ownDeclarationFile(file *shimast.SourceFile, specifier *shimast.Node) *shimast.SourceFile {
	program := analyzer.program.TSProgram

	resolved := program.GetResolvedModuleFromModuleSpecifier(file, specifier)
	if resolved == nil || resolved.IsExternalLibraryImport {
		return nil
	}

	declaring := program.GetSourceFileForResolvedModule(resolved)
	if declaring == nil || !describesJavaScript(string(declaring.FileName())) || analyzer.isLibraryFile(declaring) ||
		analyzer.excludedPackage(declaring.AsNode()) != "" ||
		program.GetProjectReferenceFromOutputDts(declaring.PathKey()) != nil {
		return nil
	}

	return declaring
}

// describesJavaScript reports whether a file name is that of the declaration
// file of a JavaScript module.
func describesJavaScript(fileName string) bool {
	return slices.ContainsFunc([]string{".d.ts", ".d.mts", ".d.cts"}, func(extension string) bool {
		return strings.HasSuffix(fileName, extension)
	})
}

// exportEquals is the name TypeScript gives the symbol of "export = value".
const exportEquals = "export="

// exportsValue reports whether a module exports something that exists at run
// time, not only types.
func (analyzer *Analyzer) exportsValue(file *shimast.SourceFile) bool {
	module := file.AsNode().Symbol()
	if module == nil {
		return false
	}

	if module.Exports().Get(exportEquals) != nil {
		return true
	}

	return slices.ContainsFunc(
		shimchecker.Checker_getExportsOfModule(analyzer.checker, module),
		func(exported *shimast.Symbol) bool {
			if exported.Flags()&shimast.SymbolFlagsAlias != noFlags {
				exported = analyzer.checker.SkipAlias(exported)
			}

			return exported.Flags()&shimast.SymbolFlagsValue != noFlags
		},
	)
}
