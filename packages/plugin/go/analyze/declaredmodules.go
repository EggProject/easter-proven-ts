package analyze

import (
	"fmt"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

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
	if element == nil || found.name != "" &&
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
	found := findModule(analyzer.program, file, specifier)

	unread := analyzer.projectFiles.isUnreadJavaScript(found)
	if !unread && !analyzer.describesJavaScript(found) || analyzer.importsOnlyTypes(file, specifier) {
		return
	}

	place := importPlace(analyzer.program, file, specifier)
	if place == nil {
		return
	}

	if !unread {
		analyzer.reportDeclaredImport(file, specifier, place, found)

		return
	}

	analyzer.report(file, place, diagnostic.Configuration, fmt.Sprintf(
		"%s is JavaScript that this import runs, and TypeScript does not read it; the proofs rely on its "+
			"checks, so set \"allowJs\": true and \"checkJs\": true, and \"maxNodeModuleJsDepth\" for a file in a "+
			"folder node_modules, or write the file in TypeScript",
		analyzer.relativePath(string(found.name)),
	))
}

// reportDeclaredImport reports the import of JavaScript that a declaration
// file of the project describes.
func (analyzer *Analyzer) reportDeclaredImport(
	file *shimast.SourceFile,
	specifier, place *shimast.Node,
	found foundModule,
) {
	suggestion := "write the module in TypeScript"
	if analyzer.importsAnotherKind(found) {
		suggestion = "declare only values of plain data in it, each with its type, such as string"
	}

	if !importsNoName(specifier) {
		suggestion += ", or use import type when only its types are needed"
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

// importsNoName reports whether a module specifier belongs to an import that
// only runs the module, such as import "./module", or that TypeScript adds.
func importsNoName(specifier *shimast.Node) bool {
	return specifier.Parent.Kind == shimast.KindImportDeclaration && specifier.Parent.ImportClause() == nil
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

// describesJavaScript reports whether an import finds a declaration file of the
// project that describes JavaScript whose behaviour the proofs would have to
// believe. The import runs that JavaScript, whatever the file exports; the
// library is no exception, because it has no JavaScript. A declaration file for
// another kind of file, such as styles.d.css.ts, can describe data; but only
// its values show it, because Node.js runs a file with an unknown extension as
// JavaScript.
func (analyzer *Analyzer) describesJavaScript(found foundModule) bool {
	if !analyzer.projectFiles.declarations[found.file] {
		return false
	}

	if !analyzer.importsAnotherKind(found) {
		return true
	}

	return slices.ContainsFunc(analyzer.exportedValues(found.file), func(exported *shimast.Symbol) bool {
		return !analyzer.isPlainDataValue(exported)
	})
}

// importsAnotherKind reports whether an import that finds a declaration file
// names a file that is neither JavaScript nor TypeScript. The import
// shop.data.js names JavaScript, also when shop.data.d.ts stands beside a file
// shop.data.
func (analyzer *Analyzer) importsAnotherKind(found foundModule) bool {
	described, exists := analyzer.describedFile(found.file)

	return analyzer.isOfAnotherKind(found.file) &&
		(!exists || path.Base(described) == path.Base(found.specifier))
}

// isOfAnotherKind reports whether a declaration file belongs to a file that is
// neither JavaScript nor TypeScript. Its name says so, as in styles.d.css.ts,
// or the file it describes exists (describedFile).
func (analyzer *Analyzer) isOfAnotherKind(file *shimast.SourceFile) bool {
	if !file.IsDeclarationFile {
		return false
	}

	_, found := analyzer.describedFile(file)

	return found || !slices.ContainsFunc([]string{".d.ts", ".d.mts", ".d.cts"}, func(extension string) bool {
		return strings.HasSuffix(string(file.FileName()), extension)
	})
}

// describedFile returns the file styles.module.css that a declaration file
// styles.module.css.d.ts belongs to, when it exists and is no JavaScript or
// TypeScript. Tools that write the types of a stylesheet use this name, beside
// the stylesheet or at the same place in another folder of "rootDirs".
// price.service.d.ts has no file price.service: it describes price.service.js.
func (analyzer *Analyzer) describedFile(file *shimast.SourceFile) (string, bool) {
	described, declares := strings.CutSuffix(string(file.FileName()), ".d.ts")

	extension := path.Ext(described)
	if !declares || extension == "" ||
		slices.Contains([]string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"}, extension) {
		return "", false
	}

	return described, slices.ContainsFunc(analyzer.sameInRoots(described), func(place string) bool {
		return analyzer.program.TSProgram.Host().FS().FileExists(shimtspath.RootedFilePathFromNormalized(place))
	})
}

// sameInRoots returns a file name and the names of the files that TypeScript
// takes for the same one, because each stands at the same place in a folder of
// "rootDirs".
func (analyzer *Analyzer) sameInRoots(fileName string) []string {
	options := analyzer.program.TSProgram.Options()
	names := []string{fileName}

	for _, root := range options.RootDirs {
		below, inRoot := strings.CutPrefix(fileName, string(root)+"/")
		if !inRoot {
			continue
		}

		for _, other := range options.RootDirs {
			names = append(names, path.Join(string(other), below))
		}
	}

	return names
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
