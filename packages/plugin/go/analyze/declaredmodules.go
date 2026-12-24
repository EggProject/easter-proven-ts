package analyze

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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
	isData := analyzer.importsData(file, found)

	suggestion := "write the module in TypeScript"
	if isData {
		suggestion = "declare only values of plain data in it, each with its type, such as string"
	}

	if specifier.Parent.Kind == shimast.KindExportDeclaration {
		suggestion += ", or use export type when only its types are needed"
	} else if !importsNoName(specifier) {
		suggestion += ", or use import type when only its types are needed"
	}

	isNamed := !strings.HasSuffix(string(found.file.FileName()), afterKind+".ts")
	if described := describedName(found.file); !isData && described != "" &&
		(isNamed || analyzer.describedFile(found.file) != "") {
		suggestion += "; when the import means " + analyzer.relativePath(described) +
			", this file has to exist and the import has to name it, with no JavaScript such as " +
			path.Base(described) + javaScriptExtension + " beside it"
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
// library is no exception, because it has no JavaScript. An import of another
// kind of file, such as a stylesheet, can bring data; but only the values in its
// declaration file show it, because Node.js runs a file with an unknown extension
// as JavaScript.
func (analyzer *Analyzer) describesJavaScript(importing *shimast.SourceFile, found foundModule) bool {
	if !analyzer.projectFiles.declarations[found.file] {
		return false
	}

	if !analyzer.importsData(importing, found) {
		return true
	}

	return slices.ContainsFunc(analyzer.exportedValues(found.file), func(exported *shimast.Symbol) bool {
		return !analyzer.isPlainDataValue(exported)
	})
}

// importsData reports whether an import that finds a declaration file loads the
// file it describes, one that is neither JavaScript nor TypeScript. That has to be
// shown: whatever else the import can load is taken for JavaScript.
func (analyzer *Analyzer) importsData(importing *shimast.SourceFile, found foundModule) bool {
	described := analyzer.describedFile(found.file)
	names := strings.TrimPrefix(found.specifier, entryMark) + analyzer.relativePath(described)

	if described == "" || strings.ContainsAny(names, notInNames) {
		return false
	}

	isLoaded := false

	for _, place := range analyzer.importedPlaces(importing, found) {
		loaded := loadedFile(analyzer.program, place)
		if loaded != "" && !analyzer.isDataFile(importing, loaded, described) {
			return false
		}

		isLoaded = isLoaded || loaded != ""
	}

	return isLoaded
}

// isDataFile reports whether a file is the one that a declaration file describes,
// or its copy in the folder of the output, and no link to JavaScript. A script
// beside it, such as shop.data.js beside shop.data, is loaded in its place once a
// build has written the script to another folder and not the file.
func (analyzer *Analyzer) isDataFile(importing *shimast.SourceFile, loaded, described string) bool {
	file := realPath(analyzer.program, loaded)

	return !isScript(file) && !fileExists(analyzer.program, loaded+javaScriptExtension) &&
		!fileExists(analyzer.program, loaded+".jsx") &&
		slices.ContainsFunc(analyzer.sameInRoots(described), func(place string) bool {
			written := outputPath(analyzer.program, importing, place)

			return realPath(analyzer.program, place) == file ||
				written != "" && realPath(analyzer.program, written) == file
		})
}

// importedPlaces returns the paths that an import can name in the file system,
// before Node.js adds an extension. It returns none when the import names a
// package without a file in it: too many fields of a package.json can decide then.
func (analyzer *Analyzer) importedPlaces(importing *shimast.SourceFile, found foundModule) []string {
	places := analyzer.placesInPaths(importing, found.specifier)

	for _, module := range importedModules(analyzer.program, importing, found.specifier) {
		if module.path != "" {
			places = append(places, analyzer.sameInRoots(module.path)...)
		} else if module.inPackage != "" {
			places = append(places, analyzer.placesInPackage(found, module.inPackage)...)
		}
	}

	return places
}

// placesInPaths returns the paths that "paths" of tsconfig.json gives for a
// module specifier. The options of a project under "references" are its own.
func (analyzer *Analyzer) placesInPaths(importing *shimast.SourceFile, specifier string) []string {
	program := analyzer.program.TSProgram

	options := program.Options()
	if referenced := program.GetRedirectForResolution(importing); referenced != nil {
		options = referenced.CompilerOptions()
	}

	if options.Paths.Size() == settings.EmptyLength || namesPath(specifier) {
		return nil
	}

	match := matchKeys(slices.Collect(options.Paths.Keys()), specifier)
	base := string(options.GetPathsBasePath(program.CommandLine().BaseDirectory()))

	var places []string
	for _, target := range options.Paths.GetOrZero(match.key) {
		places = append(places, newImportedModule(base, "./"+strings.ReplaceAll(target, anyText, match.text)).path)
	}

	return places
}

// placesInPackage returns the paths that a path in a package can lead to, in the
// folder in which TypeScript found the declaration file.
func (analyzer *Analyzer) placesInPackage(found foundModule, inPackage string) []string {
	folder, installed := installedFolder(string(found.path))
	if !installed {
		return nil
	}

	fields := packageFields(analyzer.program, folder)
	if !hasExports(fields) {
		return []string{path.Join(folder, inPackage)}
	}

	targets := targetsOf(fields["exports"], wholePackage+separator+inPackage)
	for index, target := range targets {
		targets[index] = path.Join(folder, target)
	}

	return targets
}

// describedFile returns the file that a declaration file belongs to when it is
// neither JavaScript nor TypeScript and exists, or "". It stands beside the
// declaration file or at the same place in another folder of "rootDirs".
func (analyzer *Analyzer) describedFile(file *shimast.SourceFile) string {
	described := describedName(file)

	if path.Ext(described) == "" || isScript(described) ||
		!slices.ContainsFunc(analyzer.sameInRoots(described), func(place string) bool {
			return fileExists(analyzer.program, place)
		}) {
		return ""
	}

	return described
}

// describedName returns the name of the file that a declaration file can
// describe, or "": styles.module.css for styles.module.d.css.ts and for
// styles.module.css.d.ts, the name that tools write. Only when the file exists is
// it the one: price.service.d.ts describes price.service.js.
func describedName(file *shimast.SourceFile) string {
	name, isDeclared := strings.CutSuffix(string(file.FileName()), ".ts")
	if !file.IsDeclarationFile || !isDeclared {
		return ""
	}

	if described, afterName := strings.CutSuffix(name, afterKind); afterName {
		return described
	}

	extension := path.Ext(name)

	return strings.TrimSuffix(strings.TrimSuffix(name, extension), afterKind) + extension
}

// isScript reports whether a name is one of JavaScript or TypeScript.
func isScript(name string) bool {
	return shimtspath.HasJSFileExtension(name) || shimtspath.HasTSFileExtension(name)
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

// afterKind stands in the name of a declaration file before or after the
// extension of the file it describes: styles.d.css.ts and styles.css.d.ts.
const afterKind = ".d"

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
