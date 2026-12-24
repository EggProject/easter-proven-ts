package analyze

import (
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// checkDeclaredImports reports each import of a value from a declaration file
// of the project itself. Such a file describes JavaScript, and nothing
// compares the two: the JavaScript can do anything.
func (analyzer *Analyzer) checkDeclaredImports(file *shimast.SourceFile) {
	for _, specifier := range file.Imports() {
		declaring := importedFile(analyzer.program, file, specifier)
		if declaring == nil || !analyzer.ownDeclarations[declaring] || analyzer.isLibraryFile(declaring) ||
			analyzer.importsOnlyTypes(file, specifier) || !analyzer.describesJavaScript(declaring, specifier.Text()) {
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
// export that is gone at run time, so that no JavaScript is loaded: import
// type, export type, the type import("module"), the JSDoc tag @import, and an
// import or export whose every name is dropped.
func (analyzer *Analyzer) importsOnlyTypes(file *shimast.SourceFile, specifier *shimast.Node) bool {
	statement := specifier.Parent

	switch statement.Kind {
	case shimast.KindLiteralType, shimast.KindJSImportDeclaration:
		return true
	case shimast.KindExternalModuleReference:
		return statement.Parent.IsTypeOnly() || analyzer.dropsNames(file, statement.Parent)
	case shimast.KindExportDeclaration:
		return statement.IsTypeOnly() || analyzer.dropsNames(file, statement.AsExportDeclaration().ExportClause)
	case shimast.KindImportDeclaration:
		clause := statement.ImportClause()

		return clause != nil && (clause.IsTypeOnly() || analyzer.dropsNames(file, clause))
	default:
		return false
	}
}

// namesIn returns the declarations of the names in the clause of an import
// or export: the default import, the namespace and each name in braces. It
// reports false for "export *", which names nothing.
func namesIn(clause *shimast.Node) ([]*shimast.Node, bool) {
	if clause == nil {
		return nil, false
	}

	if clause.Kind == shimast.KindNamedImports || clause.Kind == shimast.KindNamedExports {
		return clause.Elements(), true
	}

	if clause.Kind != shimast.KindImportClause {
		return []*shimast.Node{clause}, true
	}

	names, _ := namesIn(clause.AsImportClause().NamedBindings)
	if clause.Name() != nil {
		names = append([]*shimast.Node{clause}, names...)
	}

	return names, true
}

// dropsNames reports whether TypeScript leaves an import or export out of the
// JavaScript, because each name in its clause is only a type. It keeps the
// statement with "verbatimModuleSyntax" and in a JavaScript file. An import of
// a value of which only the type is used is dropped too, but it counts as a
// value here: import type says the same and stays right when the use changes.
func (analyzer *Analyzer) dropsNames(file *shimast.SourceFile, clause *shimast.Node) bool {
	names, named := namesIn(clause)
	if !named || analyzer.program.TSProgram.Options().VerbatimModuleSyntax.IsTrue() || isJavaScriptFile(file) {
		return false
	}

	return !slices.ContainsFunc(names, func(name *shimast.Node) bool {
		return !name.IsTypeOnly() && analyzer.isKept(analyzer.withoutAlias(name.Symbol()))
	})
}

// isKept reports whether an import of a symbol stays in the JavaScript.
// TypeScript writes the value of a const enum in place of its name, so nothing
// is loaded for one. With "isolatedModules" or "preserveConstEnums" it keeps
// some or all of these imports.
func (analyzer *Analyzer) isKept(symbol *shimast.Symbol) bool {
	if symbol != nil && symbol.Flags()&shimast.SymbolFlagsValue == shimast.SymbolFlagsConstEnum {
		return analyzer.program.TSProgram.Options().ShouldPreserveConstEnums()
	}

	return analyzer.isValue(symbol)
}

// withoutAlias returns what an imported or exported name stands for.
func (analyzer *Analyzer) withoutAlias(symbol *shimast.Symbol) *shimast.Symbol {
	if symbol != nil && symbol.Flags()&shimast.SymbolFlagsAlias != noFlags {
		return analyzer.checker.SkipAlias(symbol)
	}

	return symbol
}

// isValue reports whether a symbol exists at run time. A name TypeScript does
// not know can be anything.
func (*Analyzer) isValue(symbol *shimast.Symbol) bool {
	return symbol == nil || symbol.Flags()&shimast.SymbolFlagsValue != noFlags
}

// describesJavaScript reports whether a declaration file of the project, which
// a module specifier finds, describes JavaScript whose behaviour the proofs
// would have to believe. A file without a value describes none. A declaration
// file for another kind of file, such as styles.d.css.ts, can describe data;
// but only its values show it, because Node.js runs a file with an unknown
// extension as JavaScript.
func (analyzer *Analyzer) describesJavaScript(file *shimast.SourceFile, specifier string) bool {
	values := analyzer.exportedValues(file)

	if isModuleDeclaration(string(file.FileName())) && !analyzer.standsBesideOtherFile(file, specifier) {
		return len(values) > settings.EmptyLength
	}

	return slices.ContainsFunc(values, func(exported *shimast.Symbol) bool {
		return !analyzer.isPlainDataValue(exported)
	})
}

// isModuleDeclaration reports whether a file name is that of the declaration
// file of a JavaScript module.
func isModuleDeclaration(fileName string) bool {
	return slices.ContainsFunc([]string{".d.ts", ".d.mts", ".d.cts"}, func(extension string) bool {
		return strings.HasSuffix(fileName, extension)
	})
}

// standsBesideOtherFile reports whether a declaration file such as
// styles.module.css.d.ts belongs to the file styles.module.css beside it,
// which the specifier names and which is no JavaScript or TypeScript. Tools
// that write the types of a stylesheet use this name. price.service.d.ts has no
// file price.service beside it: it describes price.service.js.
func (analyzer *Analyzer) standsBesideOtherFile(file *shimast.SourceFile, specifier string) bool {
	described, declares := strings.CutSuffix(string(file.FileName()), ".d.ts")
	extension := path.Ext(described)

	return declares && extension != "" && path.Base(described) == path.Base(specifier) &&
		!slices.Contains([]string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"}, extension) &&
		analyzer.program.TSProgram.Host().FS().FileExists(shimtspath.RootedFilePathFromNormalized(described))
}

// exportEquals is the name TypeScript gives the symbol of "export = value".
const exportEquals = "export="

// exportedValues returns what a module exports that exists at run time, not
// only as a type.
func (analyzer *Analyzer) exportedValues(file *shimast.SourceFile) []*shimast.Symbol {
	module := file.AsNode().Symbol()
	if module == nil {
		return nil
	}

	exported := shimchecker.Checker_getExportsOfModule(analyzer.checker, module)
	if whole := module.Exports().Get(exportEquals); whole != nil {
		exported = append(slices.Clone(exported), whole)
	}

	var values []*shimast.Symbol

	for _, symbol := range exported {
		if value := analyzer.withoutAlias(symbol); analyzer.isValue(value) {
			values = append(values, value)
		}
	}

	return values
}
