package analyze

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

// checkImports reports each import of a file that runs JavaScript of the
// project nobody reads: JavaScript that is not in the program, or that a
// declaration file describes. Nothing compares the two, so the JavaScript can
// do anything.
func (analyzer *Analyzer) checkImports(file *shimast.SourceFile) {
	for _, specifier := range moduleSpecifiers(analyzer.program, file) {
		analyzer.checkImport(file, specifier)
	}

	analyzer.checkCreateElement(file)
}

// checkCreateElement reports the import of createElement that TypeScript adds
// for a key after a spread (findCreateElement), unless its module is of an
// installed or an excluded package or a source the plugin analyses. Because
// TypeScript adds the import only to the JavaScript, it neither reads the module
// for it nor reports that it finds none.
func (analyzer *Analyzer) checkCreateElement(file *shimast.SourceFile) {
	element, found := findCreateElement(analyzer.program, file)
	if element == nil || found.name != "" && analyzer.projectFiles.unreadCode(file, found) == "" &&
		(!analyzer.projectFiles.isOwnModule(found) || analyzer.isProjectFile(found.file)) {
		return
	}

	analyzer.reportUnproven(file, element, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, element),
		Function:   moduleTopLevel,
		Obligation: "import of createElement from \"" + found.specifier + "\"",
		Condition:  "the module belongs to an installed package or is source that the prover reads",
		Reason: "unsupported construct: for a key after a spread TypeScript calls createElement of this module, " +
			"whose code the prover does not read",
		Suggestion: "write the key before the spread; when the object that is spread has a key too, " +
			"take it out first, as in const { key, ...rest } = object",
		Candidate:  "",
		Hypotheses: nil,
	})
}

// checkImport checks one import, for checkImports.
func (analyzer *Analyzer) checkImport(file *shimast.SourceFile, specifier *shimast.Node) {
	if importsOnlyTypes(specifier) {
		return
	}

	found := findModule(analyzer.program, file, specifier)

	unread := cmp.Or(analyzer.unreadJavaScript(file, found), analyzer.ownHelpers(file, specifier, found))
	if unread == "" && !analyzer.describesJavaScript(file, found) {
		return
	}

	place := importPlace(analyzer.program, file, specifier)
	if place == nil {
		return
	}

	if unread == "" {
		analyzer.reportDeclaredImport(file, specifier, place, found)

		return
	}

	analyzer.report(file, place, diagnostic.Configuration, unread)
}

// unreadJavaScript is the message about an import that runs JavaScript of the
// project that is not in the program, or "".
func (analyzer *Analyzer) unreadJavaScript(file *shimast.SourceFile, found foundModule) string {
	const reason = "%s is JavaScript that this import runs, and TypeScript "

	if unread := analyzer.projectFiles.unreadCode(file, found); unread != "" {
		return fmt.Sprintf(
			reason+"reads %s in its place, a file of another package; the proofs rely on its checks, "+
				"so write it in TypeScript",
			analyzer.relativePath(unread),
			analyzer.relativePath(realPath(analyzer.program, string(found.name))),
		)
	}

	if analyzer.projectFiles.isUnreadJavaScript(found) {
		return fmt.Sprintf(
			reason+"does not read it; the proofs rely on its checks, so set \"allowJs\": true and "+
				"\"checkJs\": true, and \"maxNodeModuleJsDepth\" for a file in a folder node_modules, "+
				"or write the file in TypeScript",
			analyzer.relativePath(realPath(analyzer.program, string(found.name))),
		)
	}

	return ""
}

// ownHelpers is the message about a source of the project in place of tslib, or
// "". The proofs believe that the helpers do what TypeScript defines, and the
// types of a source do not say what its functions do.
func (analyzer *Analyzer) ownHelpers(
	file *shimast.SourceFile,
	specifier *shimast.Node,
	found foundModule,
) string {
	if specifier != analyzer.program.TSProgram.GetImportHelpersImportSpecifier(file.PathKey()) ||
		found.file == file || !analyzer.projectFiles.sources[found.file] ||
		!analyzer.projectFiles.isOwnModule(found) {
		return ""
	}

	return analyzer.relativeName(found.file) + " is a source of the project in place of the package tslib; " +
		"with \"importHelpers\": true the JavaScript calls the functions of this module, such as __importStar, " +
		"and nobody proves that they do what TypeScript defines, so install tslib or remove \"importHelpers\""
}

// reportDeclaredImport reports the import of JavaScript that a declaration
// file of the project describes.
func (analyzer *Analyzer) reportDeclaredImport(
	file *shimast.SourceFile,
	specifier, place *shimast.Node,
	found foundModule,
) {
	imported := analyzer.importsData(file, found)

	suggestion := "write the module in TypeScript"
	if imported.isData {
		suggestion = "declare only values of plain data in it, each with its type, such as string"
	} else if specifier == analyzer.program.TSProgram.GetImportHelpersImportSpecifier(file.PathKey()) {
		suggestion = "install tslib or remove \"importHelpers\""
	}

	if specifier.Parent.Kind == shimast.KindExportDeclaration {
		suggestion += ", or use export type when only its types are needed"
	} else if !importsNoName(specifier) {
		suggestion += ", or use import type when only its types are needed"
	}

	if !imported.isData {
		suggestion += analyzer.repairOfData(file, found, imported.obstacle)
	}

	analyzer.reportUnproven(file, place, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, place),
		Function:   moduleTopLevel,
		Obligation: "import of \"" + specifier.Text() + "\"",
		Condition:  "the JavaScript does what " + analyzer.relativeName(found.file) + " declares",
		Reason: "unsupported construct: a declaration file of the project describes JavaScript " +
			"the prover does not read",
		Suggestion: suggestion,
		Candidate:  "",
		Hypotheses: nil,
	})
}

// repairOfData is the end of the suggestion for an import that can mean a file
// which is no JavaScript, or "": what has to change so that it loads this file.
func (analyzer *Analyzer) repairOfData(file *shimast.SourceFile, found foundModule, obstacle string) string {
	isNamed := !strings.HasSuffix(string(found.file.FileName()), afterKind+typeScriptExtension)
	exists := analyzer.describedFile(file, found.file)
	start := "; when the import means " + analyzer.relativePath(cmp.Or(exists, describedName(found.file)))

	switch {
	case obstacle != "":
		return start + ", remove " + analyzer.relativePath(realPlace(analyzer.program, obstacle)) +
			", or what leads the import to it"
	case exists != "" || isNamed && describedName(found.file) != "":
		return start + ", this file has to exist and the import has to name it, with none of the characters " +
			notInNames + " in the path"
	default:
		return ""
	}
}

// importsNoName reports whether a module specifier belongs to an import that
// only runs the module, such as import "./module", or that TypeScript adds.
func importsNoName(specifier *shimast.Node) bool {
	return specifier.Parent.Kind == shimast.KindImportDeclaration && specifier.Parent.ImportClause() == nil
}

// importsOnlyTypes reports whether an import or export says itself that it
// brings only types: import type, export type, the type import("module") and
// the JSDoc tag @import. No compiler writes these into the JavaScript. Every
// other form stays in the output of one of them: Vite keeps some names of types,
// because it reads one file at a time, and Node.js keeps import { type Price }.
func importsOnlyTypes(specifier *shimast.Node) bool {
	statement := specifier.Parent

	switch statement.Kind {
	case shimast.KindLiteralType, shimast.KindJSImportDeclaration:
		return true
	case shimast.KindExternalModuleReference:
		return statement.Parent.IsTypeOnly()
	case shimast.KindExportDeclaration:
		return statement.IsTypeOnly()
	case shimast.KindImportDeclaration:
		clause := statement.ImportClause()

		return clause != nil && clause.IsTypeOnly()
	default:
		return false
	}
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

// describesJavaScript reports whether an import finds a declaration file of the
// project that describes JavaScript whose behaviour the proofs would have to
// believe. The import runs that JavaScript, whatever the file exports; the
// library is no exception, because it has no JavaScript. An import of another
// kind of file, such as a stylesheet, can bring data; but only the values in its
// declaration file show it, because Node.js runs a file with an unknown extension
// as JavaScript.
func (analyzer *Analyzer) describesJavaScript(importing *shimast.SourceFile, found foundModule) bool {
	if !analyzer.projectFiles.declarations[found.file] {
		return false
	}

	if !analyzer.importsData(importing, found).isData {
		return true
	}

	return slices.ContainsFunc(analyzer.exportedValues(found.file), func(exported *shimast.Symbol) bool {
		return !analyzer.isPlainDataValue(exported)
	})
}

// exportEquals is the name TypeScript gives the symbol of "export = value".
const exportEquals = "export="

// exportedValues returns what a module exports that exists at run time, not
// only as a type. After "export = value" that is the whole value.
func (analyzer *Analyzer) exportedValues(file *shimast.SourceFile) []*shimast.Symbol {
	module := file.AsNode().Symbol()
	if module == nil {
		return nil
	}

	exported := shimchecker.Checker_getExportsOfModule(analyzer.checker, module)
	if whole := module.Exports().Get(exportEquals); whole != nil {
		exported = []*shimast.Symbol{whole}
	}

	var values []*shimast.Symbol

	for _, symbol := range exported {
		if value := analyzer.withoutAlias(symbol); analyzer.isValue(value) {
			values = append(values, value)
		}
	}

	return values
}
