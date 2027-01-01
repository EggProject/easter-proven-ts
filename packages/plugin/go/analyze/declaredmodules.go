package analyze

import (
	"cmp"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimcore "github.com/microsoft/typescript-go/shim/core"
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
	analyzer.checkOtherRuntimes(file)
}

// isUnreadMaker reports whether the prover cannot read the module of createElement.
func (analyzer *Analyzer) isUnreadMaker(file *shimast.SourceFile, found foundModule) bool {
	return found.name == "" || analyzer.unreadPlace(file, found) != nil ||
		analyzer.projectFiles.isOwnModule(found) && !analyzer.isProjectFile(found.file)
}

// checkCreateElement reports the import of createElement that TypeScript adds
// for a key after a spread (findCreateElement), unless its module is of an
// installed or an excluded package or a source the plugin analyses. Because
// TypeScript adds the import only to the JavaScript, it neither reads the module
// for it nor reports that it finds none.
func (analyzer *Analyzer) checkCreateElement(file *shimast.SourceFile) {
	element, found := findCreateElement(analyzer.program, file)
	if element == nil || !analyzer.isUnreadMaker(file, found) {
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

// checkOtherRuntimes checks the modules that a tool can import for the elements of a file in
// place of the one that TypeScript imports: the one for the development, that of a
// configuration nearer to the file, and the one of React, which a bundler takes when no
// configuration names one (https://oxc.rs/docs/guide/usage/transformer/jsx.html).
func (analyzer *Analyzer) checkOtherRuntimes(file *shimast.SourceFile) {
	if file.ScriptKind == shimcore.ScriptKindTS {
		return
	}

	element := firstNode(file.AsNode(), isJSX)
	if element == nil {
		return
	}

	known, isRead := analyzer.runtimeOf(file)
	if !isRead {
		return
	}

	others := slices.DeleteFunc(analyzer.runtimesOf(file, known.specifier), func(specifier string) bool {
		return specifier == known.specifier
	})

	for _, specifier := range others {
		found := known
		found.specifier, found.isOther = specifier, true

		if unread := analyzer.unreadPlace(file, found); unread != nil {
			analyzer.report(file, element, diagnostic.Configuration, analyzer.unreadMessage(*unread, found))

			return
		}
	}
}

// runtimeOf returns the module that TypeScript imports for JSX, or an empty one, and reports
// whether its types come from an installed package or from none.
func (analyzer *Analyzer) runtimeOf(file *shimast.SourceFile) (foundModule, bool) {
	_, runtime := analyzer.program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey())
	if runtime == nil {
		return foundModule{file: nil, specifier: "", name: "", path: "", isOther: false}, true
	}

	known := findModule(analyzer.program, file, runtime)
	_, inPackage := installedFolder(string(known.path))

	return known, known.name == "" || inPackage
}

// developmentRuntime is the end of the name of the module that makes the elements of a build for the
// development.
const developmentRuntime = "/jsx-dev-runtime"

// runtimesOf returns the names of the modules that a tool can import for JSX in a file.
func (analyzer *Analyzer) runtimesOf(file *shimast.SourceFile, known string) []string {
	const ownRuntime = "/jsx-runtime"

	sources := []string{"react"}
	if known != "" {
		sources = []string{known[:strings.LastIndex(known, separator)]}
	}

	for _, options := range analyzer.configurationsOf(file) {
		if options.JsxImportSource != "" {
			sources = append(sources, options.JsxImportSource)
		}
	}

	slices.Sort(sources)
	sources = slices.Compact(sources)

	names := slices.Clone(sources)
	for index, source := range sources {
		names[index] = source + ownRuntime
	}

	for _, source := range sources {
		names = append(names, source+developmentRuntime)
	}

	return names
}

// askedImport is everything on which the answer of unreadPlace depends.
type askedImport struct {
	file    *shimast.SourceFile
	options *shimcore.CompilerOptions
	// folders are the ones in which the search starts, and configurations the names of those
	// that can decide for the importing file.
	folders        string
	configurations string
	specifier      string
	path           shimtspath.RootedFilePath
	isOther        bool
}

// unreadPlace returns the first place to which an import can lead and where something
// can run that nobody has read, or nil. It asks for an import whose types come from an
// installed package or from JSON; the declarations of the project itself are judged by
// describesJavaScript.
func (analyzer *Analyzer) unreadPlace(file *shimast.SourceFile, found foundModule) *importedPlace {
	if namesPath(found.specifier) {
		return nil
	}

	var configurations []string
	for _, options := range analyzer.configurationsOf(file) {
		configurations = append(configurations, string(options.ConfigFilePath))
	}

	asked := askedImport{
		folders:        strings.Join(analyzer.projectFiles.manifests.startFolders(file), "\x00"),
		configurations: strings.Join(configurations, "\x00"),
		specifier:      found.specifier, path: found.path, file: found.file, options: optionsOf(analyzer.program, file),
		isOther: found.isOther,
	}

	unread, isKnown := analyzer.projectFiles.unread[asked]
	if !isKnown {
		unread = analyzer.findUnreadPlace(file, found)
		analyzer.projectFiles.unread[asked] = unread
	}

	return unread
}

// findUnreadPlace is unreadPlace for the first import that asks.
func (analyzer *Analyzer) findUnreadPlace(file *shimast.SourceFile, found foundModule) *importedPlace {
	folder, inPackage := installedFolder(string(found.path))

	switch {
	case inPackage:
		folder = realPath(analyzer.program, folder)
	case found.name == "":
		// A declaration such as declare module "*?raw" stands for a file and what a bundler makes
		// of it, and the text behind the ? is no part of the path.
		found.specifier, _, _ = strings.Cut(found.specifier, "?")
	case found.file != nil && found.file.ScriptKind == shimcore.ScriptKindJSON:
		return analyzer.loadsOnly(file, found, string(found.name)).obstacle
	default:
		return nil
	}

	reader := &placeReader{
		analyzer: analyzer, files: analyzer.projectFiles, importing: file,
		isData: func(name string) bool {
			return fileExists(analyzer.program, name) && !analyzer.canBeCode(name, found)
		},
		readsPackage: true, read: folder, isOther: found.isOther,
		projects: []outputFolders{outputFoldersOf(analyzer.program, file)}, endings: analyzer.endingsOf(file),
	}
	places := reader.places(found.specifier)

	unread := slices.IndexFunc(places, importedPlace.isRefused)
	if unread == notFound {
		return nil
	}

	return &places[unread]
}

// canBeCode reports whether a file that an import loads can be code, while
// TypeScript reads another file. JSON is never code, but its values have the types
// that TypeScript reads only in the place of JSON of the same shape. Node.js runs a file with
// an unknown extension as JavaScript, so another file counts as data only when
// TypeScript reads the declaration of data in a file with the same extension. Without a
// file, as for declare module "*.css", the import itself has to name a file of this kind.
func (analyzer *Analyzer) canBeCode(name string, found foundModule) bool {
	if canBeScript(name) {
		return true
	}

	extension, read := path.Ext(name), found.file

	switch {
	case read == nil:
		return path.Ext(found.specifier) != extension || !neverRuns(name)
	case extension == jsonExtension && read.ScriptKind == shimcore.ScriptKindJSON:
		return !analyzer.hasTypesOf(name, string(read.FileName()))
	default:
	}

	return path.Ext(describedName(read)) != extension || !analyzer.declaresOnlyData(read)
}

// unreadJavaScript is the message about an import that runs JavaScript of the
// project that is not in the program, or "".
func (analyzer *Analyzer) unreadJavaScript(file *shimast.SourceFile, found foundModule) string {
	if unread := analyzer.unreadPlace(file, found); unread != nil {
		return analyzer.unreadMessage(*unread, found)
	}

	if name := analyzer.nameOfRunner(file, found); name != "" {
		return "a runner has a module of its own with the name " + strconv.Quote(name) + " and runs it in place of " +
			analyzer.relativePath(realPath(analyzer.program, string(found.name))) +
			", which TypeScript reads; the proofs rely on its checks, so give the module of the project another name"
	}

	if analyzer.projectFiles.isUnreadJavaScript(found) {
		return analyzer.relativePath(realPath(analyzer.program, string(found.name))) + isJavaScriptThatRuns +
			", and TypeScript does not read it; the proofs rely on its checks, so set \"allowJs\": true and " +
			"\"checkJs\": true, and \"maxNodeModuleJsDepth\" for a file in a folder node_modules, " +
			"or write the file in TypeScript"
	}

	return ""
}

const isJavaScriptThatRuns = " is JavaScript that this import runs"

// unreadMessage is the message about a place that unreadPlace has found.
func (analyzer *Analyzer) unreadMessage(unread importedPlace, found foundModule) string {
	place := unread.path
	if place != "" {
		place = realPlace(analyzer.program, place)
	}

	name, repair := analyzer.relativePath(place)+isJavaScriptThatRuns, "write it in TypeScript"

	switch {
	case unread.name != "":
		name = strconv.Quote(unread.name) + " is a path that programs read in different ways"
		repair = "the path " + plainNames
	case unread.isPackage:
	case shimtspath.HasTSFileExtension(place):
		name = analyzer.relativePath(place) + " is TypeScript outside of the program that this import runs"
		repair = "add it to \"include\""
	case !fileExists(analyzer.program, place):
		name = analyzer.relativePath(place) + " is a place to which this import can lead, and it is not shown " +
			"what runs there"
		repair = "let it name one file that the project has, with its extension"
	case path.Base(place) == settings.PackageFile:
		name = analyzer.relativePath(place) + " leads this import to a place that programs read in different ways"
		repair = "write strict JSON, one entry with the whole name of the import, and neither false nor a global " +
			"variable in its place"
	case path.Ext(place) == jsonExtension:
		name = analyzer.relativePath(place) + " is JSON to which this import can lead"
		repair = repairOfJSON(found)
	case !canBeScript(place):
		name = analyzer.relativePath(place) + " is a file that a program can run as JavaScript"
		repair = "write it in TypeScript, or let every condition lead to a file of this kind with declared data"
	default:
	}

	return name + ", and TypeScript reads " + analyzer.readInPlace(found) +
		"; the proofs rely on its checks, so " + repair
}

// repairOfJSON is what helps when an import can lead to JSON that TypeScript does not read.
func repairOfJSON(found foundModule) string {
	if found.file != nil && found.file.ScriptKind == shimcore.ScriptKindJSON {
		return "give both files the same keys and values of the same kinds, or let every condition lead to one file"
	}

	return "let every condition lead to JSON, or write the module in TypeScript"
}

// readInPlace says what TypeScript reads in place of the module that runs.
func (analyzer *Analyzer) readInPlace(found foundModule) string {
	if found.name == "" {
		return "the declaration of a module with this name, or none, in its place"
	}

	read := analyzer.relativePath(realPath(analyzer.program, string(found.name))) + " in its place"
	if analyzer.projectFiles.isOwnModule(found) {
		return read
	}

	return read + ", a file of another package"
}

// nameOfRunner returns the name under which a runner has a module of its own while an import of
// it finds a file of the project, or "": Node.js takes its own util before the one in
// node_modules (https://nodejs.org/api/modules.html#built-in-modules).
func (analyzer *Analyzer) nameOfRunner(file *shimast.SourceFile, found foundModule) string {
	if found.name == "" || namesPath(found.specifier) || !analyzer.projectFiles.isOwnModule(found) {
		return ""
	}

	manifests := analyzer.projectFiles.manifests
	modules := manifests.importedModules(file, found.specifier)

	index := slices.IndexFunc(modules, func(module *importedModule) bool {
		isRunnersOwn := isOfRunner(module.name) || slices.Contains(modulesOfOtherRunners(), module.name)

		// An entry of "imports" can lead to this name under one condition and to the file that
		// TypeScript reads under another one.
		return isRunnersOwn && (!module.isEntry || analyzer.isFoundIn(found, manifests.packageFolders(module)))
	})
	if index < settings.FirstElement {
		return ""
	}

	return modules[index].name
}

// isFoundIn reports whether TypeScript found a module in one of some folders, also behind a link.
func (analyzer *Analyzer) isFoundIn(found foundModule, folders []string) bool {
	return slices.ContainsFunc(folders, func(folder string) bool {
		return isInFolder(string(found.path), folder) ||
			isInFolder(realPath(analyzer.program, string(found.name)), realPath(analyzer.program, folder))
	})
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
	obstacle *importedPlace,
) string {
	name := describedName(found.file)
	described := analyzer.describedFile(file, found.file)
	repair := "this file has to exist"

	switch {
	case described != "" && obstacle != nil && obstacle.path != "":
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
	obstacle *importedPlace,
) string {
	inTheWay := realPlace(analyzer.program, obstacle.path)

	switch {
	case obstacle.isNamed || inTheWay == data ||
		!fileExists(analyzer.program, inTheWay) && !folderExists(analyzer.program, inTheWay):
		return "import this file by its own name, as in " +
			strconv.Quote(analyzer.ownName(importing, specifier, data, inTheWay))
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
