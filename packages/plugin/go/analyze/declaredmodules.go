package analyze

import (
	"cmp"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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
	if element == nil || found.name != "" && !analyzer.unreadCode(file, found).exists() &&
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

	// checkLibraryScripts compares the JavaScript of the library.
	if analyzer.isLibraryFile(found.file) && slices.Contains(file.Imports(), specifier) {
		return
	}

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

// unreadCode is the code of the project that an import can run in place of the file
// that TypeScript reads.
func (analyzer *Analyzer) unreadCode(file *shimast.SourceFile, found foundModule) unreadCode {
	return analyzer.projectFiles.unreadCode(file, found, func(name string) bool {
		return analyzer.canBeCode(name, found.file)
	})
}

// canBeCode reports whether a file that an import loads can be code, while
// TypeScript reads another file. JSON is never code. Node.js runs a file with an
// unknown extension as JavaScript, so another file counts as data only when
// TypeScript reads the declaration of data in a file with the same extension.
func (analyzer *Analyzer) canBeCode(name string, read *shimast.SourceFile) bool {
	if canBeScript(name) {
		return true
	}

	extension := path.Ext(name)

	return extension != jsonExtension &&
		(read == nil || path.Ext(describedName(read)) != extension || !analyzer.declaresOnlyData(read))
}

// unreadJavaScript is the message about an import that runs JavaScript of the
// project that is not in the program, or "".
func (analyzer *Analyzer) unreadJavaScript(file *shimast.SourceFile, found foundModule) string {
	const isJavaScript = " is JavaScript that this import runs"

	if unread := analyzer.unreadCode(file, found); unread.exists() {
		name, repair := analyzer.relativePath(cmp.Or(unread.folder, unread.file))+isJavaScript, "write it in TypeScript"

		switch {
		case unread.name != "":
			name = strconv.Quote(unread.name) + " is a path that programs read in different ways"
			repair = "the path " + plainNames
		case shimtspath.HasTSFileExtension(unread.file):
			name = analyzer.relativePath(unread.file) + " is TypeScript outside of the program that this import runs"
			repair = "add it to \"include\""
		case unread.file != "" && !canBeScript(unread.file):
			name = analyzer.relativePath(unread.file) + " is a file that a program can run as JavaScript"
			repair = "write it in TypeScript, or let every condition lead to a file of this kind with declared data"
		default:
		}

		return fmt.Sprintf(
			"%s, and TypeScript reads %s in its place, a file of another package; the proofs rely on its checks, so %s",
			name, analyzer.relativePath(realPath(analyzer.program, string(found.name))), repair,
		)
	}

	if analyzer.projectFiles.isUnreadJavaScript(found) {
		return analyzer.relativePath(realPath(analyzer.program, string(found.name))) + isJavaScript +
			", and TypeScript does not read it; the proofs rely on its checks, so set \"allowJs\": true and " +
			"\"checkJs\": true, and \"maxNodeModuleJsDepth\" for a file in a folder node_modules, " +
			"or write the file in TypeScript"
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
func (analyzer *Analyzer) repairOfData(
	file *shimast.SourceFile,
	found foundModule,
	obstacle importedPlace,
) string {
	name := describedName(found.file)
	described := analyzer.describedFile(file, found.file)
	repair := "this file has to exist"

	switch {
	case described != "" && obstacle.path != "":
		repair = analyzer.repairOfImport(file, found.specifier, realPlace(analyzer.program, described), obstacle)
	case described != "":
		repair = "the import has to name it, and the path " + plainNames
	case canBeScript(name) || strings.HasSuffix(string(found.file.FileName()), afterKind+typeScriptExtension):
		repair = ""
	default:
	}

	if repair == "" {
		return ""
	}

	return "; when the import means " + analyzer.relativePath(cmp.Or(described, name)) + ", " + repair
}

// repairOfImport is repairOfData for an import with an obstacle, or "". It says
// "remove" only of a file that a runner finds by its search. Where a package.json
// leads, or to a file that does not exist, another name helps.
func (analyzer *Analyzer) repairOfImport(
	importing *shimast.SourceFile,
	specifier, data string,
	obstacle importedPlace,
) string {
	inTheWay := realPlace(analyzer.program, obstacle.path)

	switch {
	case obstacle.isNamed || !fileExists(analyzer.program, inTheWay) && !folderExists(analyzer.program, inTheWay):
		return "import this file by its own name, as in " +
			strconv.Quote(analyzer.ownName(importing, specifier, data, inTheWay))
	case inTheWay == data:
		return ""
	default:
		return "remove " + analyzer.relativePath(inTheWay) + ", or what leads the import to it"
	}
}

// ownName returns a module specifier that names a file of data itself: by the
// package in whose folder it stands, when the import names this package and the
// package has no "exports", or else by the path from the importing file.
func (analyzer *Analyzer) ownName(importing *shimast.SourceFile, specifier, data, folder string) string {
	inPackage, isInside := strings.CutPrefix(data, folder+separator)
	if isInside && !strings.HasPrefix(specifier, entryMark) &&
		!hasExports(analyzer.projectFiles.manifests.fields(folder)) {
		return path.Join(specifier, inPackage)
	}

	name, pathError := filepath.Rel(path.Dir(string(importing.FileName())), data)
	if pathError != nil {
		return data
	}

	if name = filepath.ToSlash(name); !strings.HasPrefix(name, folderAbove+separator) {
		name = currentFolder + separator + name
	}

	return name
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
// library, whose JavaScript the plugin knows, does not come here (checkImport). An import of another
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

	return !analyzer.declaresOnlyData(found.file)
}

// declaresOnlyData reports whether every value that a declaration file exports is
// plain data.
func (analyzer *Analyzer) declaresOnlyData(file *shimast.SourceFile) bool {
	return !slices.ContainsFunc(analyzer.exportedValues(file), func(exported *shimast.Symbol) bool {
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
