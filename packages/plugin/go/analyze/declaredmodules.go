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
	if element == nil || found.name != "" && analyzer.projectFiles.unreadPackage(file, found) == "" &&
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

	unread := analyzer.unreadJavaScript(file, found)
	if unread == "" && !analyzer.describesJavaScript(found) {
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

	if folder := analyzer.projectFiles.unreadPackage(file, found); folder != "" {
		return fmt.Sprintf(
			reason+"reads %s in its place, a file of another package; the proofs rely on its checks, "+
				"so write the package in TypeScript",
			analyzer.relativePath(folder),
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

	if specifier.Parent.Kind == shimast.KindExportDeclaration {
		suggestion += ", or use export type when only its types are needed"
	} else if !importsNoName(specifier) {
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

	return found || !slices.ContainsFunc(shimtspath.SupportedDeclarationExtensions, func(extension string) bool {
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
		shimtspath.HasJSFileExtension(described) || shimtspath.HasTSFileExtension(described) {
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
