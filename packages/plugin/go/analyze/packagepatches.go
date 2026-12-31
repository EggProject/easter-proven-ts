package analyze

import (
	"cmp"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimparser "github.com/microsoft/typescript-go/shim/parser"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The exports of a CommonJS file are an object that every file which loads it can change while
// the program runs: require("prices").priceOf = () => "wrong". So the proof of such a function
// needs that no other package which the project loads can load this one, and that the project
// only reads its functions. The names of an ES module are read-only for everybody else
// (https://nodejs.org/api/modules.html, https://tc39.es/ecma262/#sec-module-namespace-exotic-objects).

// packageLoads says which files load the packages of a project.
type packageLoads struct {
	// loading are the first files of other packages that load something from a package, by the
	// real path of its folder. pnpm links one folder to many places.
	loading map[string]string
	// changed are the packages whose object the project uses for more than reading a member,
	// with the first place.
	changed map[string]string
	// folders are those in which files were looked for.
	folders map[string]bool
	// unknown is the place of the first load whose name only the run knows, or "".
	unknown string
}

// whyExportsChange says how other code can put a function in the place of the export of a
// CommonJS file, or is "".
func (analyzer *Analyzer) whyExportsChange(function *packageFunction) string {
	if analyzer.packages.loads == nil {
		analyzer.packages.loads = analyzer.readLoads()
	}

	loads := analyzer.packages.loads

	if place := loads.changed[function.packageName]; place != "" {
		return place + " can change the exports of the package, which is no ES module"
	}

	if name := loads.loading[realPath(analyzer.program, function.folder)]; name != "" {
		return analyzer.relativePath(name) +
			" loads the package, which is no ES module, and can change its exports"
	}

	if loads.unknown != "" {
		return loads.unknown + " loads a file whose name only the run knows, and can change the exports of the " +
			"package, which is no ES module"
	}

	return ""
}

// loadReader reads every file that a project can load from its packages.
type loadReader struct {
	*packageLoads

	analyzer *Analyzer
	seen     map[string]bool
	files    []string
}

func (analyzer *Analyzer) readLoads() *packageLoads {
	reader := &loadReader{
		packageLoads: &packageLoads{
			loading: map[string]string{}, changed: map[string]string{}, folders: map[string]bool{}, unknown: "",
		},
		analyzer: analyzer, seen: map[string]bool{}, files: nil,
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			reader.readProjectFile(file)
		}
	}

	// One load with an unknown name already leaves every CommonJS function undecided.
	for reader.unknown == "" && len(reader.files) > settings.EmptyLength {
		name := reader.files[settings.FirstElement]
		reader.files = reader.files[singleArgument:]
		reader.readFile(name)
	}

	return reader.packageLoads
}

// readProjectFile adds what a file of the project loads.
func (reader *loadReader) readProjectFile(file *shimast.SourceFile) {
	reader.analyzer.findChangedExports(file, reader.changed)

	for _, specifier := range moduleSpecifiers(reader.analyzer.program, file) {
		if !importsOnlyTypes(specifier) {
			reader.addModules(reader.analyzer.projectFiles.manifests.importedModules(file, specifier.Text()), "")
		}
	}

	if !file.IsDeclarationFile {
		reader.readUnknownLoads(file)
	}
}

// addModules adds the files that can run for modules. from is the real path of the file of a
// package that loads them, or "" for one of the project.
func (reader *loadReader) addModules(modules []*importedModule, from string) {
	for _, module := range modules {
		reader.addFiles(reader.filesOf(module), from)
	}
}

// filesOf are the files that can run for a module, none for one that a runner brings itself. The
// proofs rest on the package.json that chooses them, and on the places where none was found.
func (reader *loadReader) filesOf(module *importedModule) []string {
	manifests := reader.analyzer.projectFiles.manifests

	if module.path != "" {
		return manifests.filesFor(module.path)
	}

	if isOfRunner(module.name) {
		return nil
	}

	var files []string
	for _, folder := range manifests.packageFolders(module) {
		files = append(files, manifests.runningFiles(folder, module)...)
		reader.analyzer.packages.restsOnManifest(manifests, folder)
		reader.folders[folder] = true
	}

	reader.restsOnNearerFolders(module)

	return files
}

// restsOnNearerFolders notes that no package is nearer than the found one, or that there is none,
// because one that comes later can run and change the exports.
func (reader *loadReader) restsOnNearerFolders(module *importedModule) {
	if module.packageName == "" {
		return
	}

	for folder := range foldersOfModules(module) {
		if folderExists(reader.analyzer.program, folder) {
			return
		}

		reader.analyzer.packages.digests[path.Join(folder, settings.PackageFile)] = ""
	}
}

// isOfRunner reports whether a name is one of the modules that a runner brings itself.
func isOfRunner(name string) bool {
	name = strings.TrimPrefix(name, "node:")

	return slices.Contains(harmlessModules(), name) || slices.Contains(otherModules(), name)
}

func (reader *loadReader) addFiles(names []string, from string) {
	for _, name := range names {
		if name != "" && reader.analyzer.projectFiles.manifests.hasFile(name) {
			reader.addFile(name, from)
		}
	}
}

func (reader *loadReader) addFile(name, from string) {
	program := reader.analyzer.program

	if link, isInstalled := installedFolder(name); isInstalled && from != "" {
		folder := realPath(program, link)
		if reader.loading[folder] == "" && !isOfPackageIn(from, folder) {
			reader.loading[folder] = from
		}
	}

	if actual := realPath(program, name); isJavaScript(name) && !reader.seen[actual] {
		reader.seen[actual] = true
		reader.files = append(reader.files, name)
	}
}

// isOfPackageIn reports whether a file belongs to the package in a folder, and not to one in the
// node_modules of that folder.
func isOfPackageIn(name, folder string) bool {
	if own, isInstalled := installedFolder(name); isInstalled {
		return own == folder
	}

	return isInFolder(name, folder)
}

// readFile adds what a file of a package loads. The proofs rest on its text. A runner looks for
// the modules from the real path of the file (https://nodejs.org/api/modules.html#all-together).
func (reader *loadReader) readFile(name string) {
	place := shimtspath.RootedFilePathFromNormalized(name)

	text, exists := reader.analyzer.program.TSProgram.Host().FS().ReadFile(place)
	if !exists || !reader.analyzer.packages.rests(name, text) {
		reader.addUnknown(reader.analyzer.relativePath(name))

		return
	}

	var options shimast.SourceFileParseOptions

	options.FileName = place
	file := shimparser.ParseSourceFile(options, text, shimcore.ScriptKindJS)

	actual := realPath(reader.analyzer.program, name)

	for _, specifier := range reader.readUnknownLoads(file) {
		reader.addModules(reader.modulesFrom(path.Dir(actual), specifier), actual)
	}
}

// modulesFrom are the modules that a specifier in a folder of a package names.
func (reader *loadReader) modulesFrom(folder, specifier string) []*importedModule {
	if !strings.HasPrefix(specifier, entryMark) {
		return []*importedModule{newImportedModule(folder, specifier)}
	}

	manifests := reader.analyzer.projectFiles.manifests
	around := nearestManifest(manifests.program, folder)

	var modules []*importedModule
	for _, target := range manifests.targetsOf(around, manifests.fields(around)["imports"], specifier) {
		modules = append(modules, newImportedModule(around, target))
	}

	return modules
}

func (reader *loadReader) addUnknown(place string) {
	if reader.unknown == "" {
		reader.unknown = place
	}
}

// readUnknownLoads returns the names of the modules that a file loads, and notes the first place
// that can load one by a name that is not written there.
func (reader *loadReader) readUnknownLoads(file *shimast.SourceFile) []string {
	var specifiers []string

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		switch specifier := specifierOf(node); {
		case specifier != nil && isTextLiteral(specifier) && !namesLoader(skipOuter(specifier).Text()):
			specifiers = append(specifiers, skipOuter(specifier).Text())
		case specifier != nil || loadsByOtherWay(node):
			reader.addUnknown(reader.analyzer.location(file, node))
		default:
		}

		return node.ForEachChild(visit)
	}

	file.AsNode().ForEachChild(visit)

	return specifiers
}

// specifierOf is the expression that names the module which an import, an export or a call loads,
// or nil.
func specifierOf(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindImportDeclaration, shimast.KindExportDeclaration:
		return node.ModuleSpecifier()
	case shimast.KindExternalModuleReference:
		return node.Expression()
	case shimast.KindCallExpression:
		if isLoader(node.Expression()) && len(node.Arguments()) > settings.EmptyLength {
			return node.Arguments()[settings.FirstElement]
		}
	default:
	}

	return nil
}

// namesLoader reports whether a specifier names the module of Node.js whose members load every
// file and give the loaded ones (https://nodejs.org/api/module.html).
func namesLoader(specifier string) bool {
	return strings.TrimPrefix(specifier, "node:") == moduleName
}

func isLoader(callee *shimast.Node) bool {
	return callee.Kind == shimast.KindImportKeyword || hasName(callee, requireName)
}

// loadsByOtherWay reports whether an expression can lead to a module in another way than by a call
// that states it: require that is handed on, the loader of another file, a text that runs as code,
// and the modules that were loaded.
func loadsByOtherWay(node *shimast.Node) bool {
	if isMemberAccess(node) {
		return isMemberOfLoader(node)
	}

	if node.Kind != shimast.KindIdentifier || isNameOfMember(node) {
		return false
	}

	switch node.Text() {
	case requireName:
		return !isHarmlessRequire(node, node.Parent)
	case evalFunction:
		return callOf(node) != nil
	case "createRequire":
		return true
	default:
		return false
	}
}

// isMemberOfLoader reports whether a member gives another loader or a module, as
// require.main.require and module.parent do.
func isMemberOfLoader(member *shimast.Node) bool {
	switch textOfKey(keyOfAccess(member)) {
	case requireName:
		return !isWritten(member)
	case "createRequire", "getBuiltinModule", "mainModule":
		return true
	case childrenList, "parent", "constructor":
		return isModuleObject(skipOuter(member.Expression()))
	default:
		return false
	}
}

// isModuleObject reports whether an expression is module or require.main.
func isModuleObject(object *shimast.Node) bool {
	return hasName(object, moduleName) || isMemberAccess(object) &&
		textOfKey(keyOfAccess(object)) == mainMember && hasName(skipOuter(object.Expression()), requireName)
}

// isHarmlessRequire reports whether a use of require calls it, asks what it is, reads a member
// that gives no module, or is another name.
func isHarmlessRequire(use, parent *shimast.Node) bool {
	switch parent.Kind {
	case shimast.KindCallExpression:
		return parent.Expression() == use
	case shimast.KindTypeOfExpression:
		return true
	case shimast.KindParameter, shimast.KindPropertyAssignment, shimast.KindMethodDeclaration:
		return parent.Name() == use
	case shimast.KindPropertyAccessExpression:
		return slices.Contains([]string{mainMember, resolveMethod}, parent.Name().Text())
	default:
		return false
	}
}

// findChangedExports notes the packages whose object a file of the project uses for more than
// reading a member, so that code that nobody follows can change the functions in it.
func (analyzer *Analyzer) findChangedExports(file *shimast.SourceFile, changed map[string]string) {
	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		specifier := cmp.Or(requiredName(node), unfollowedImport(node), analyzer.packageUsedWhole(node))
		if specifier != "" {
			for _, name := range analyzer.packagesBehind(file, specifier) {
				changed[name] = cmp.Or(changed[name], analyzer.location(file, node))
			}
		}

		return node.ForEachChild(visit)
	}

	file.AsNode().ForEachChild(visit)
}

// packagesBehind are the packages that a specifier can name, also one such as #prices, which
// stands in the field "imports" of a package.json, or one from "paths" of tsconfig.json.
func (analyzer *Analyzer) packagesBehind(file *shimast.SourceFile, specifier string) []string {
	var names []string

	for _, module := range analyzer.projectFiles.manifests.importedModules(file, specifier) {
		if module.packageName != "" {
			names = append(names, module.packageName)
		}
	}

	for _, place := range analyzer.placesInPaths(file, specifier) {
		if name, isInstalled := installedPackage(place); isInstalled {
			names = append(names, name)
		}
	}

	return names
}

// unfollowedImport is the specifier of a call such as import("prices").then(change), whose
// promise goes to code that nobody follows, or "".
func unfollowedImport(node *shimast.Node) string {
	if node.Kind != shimast.KindCallExpression || node.Expression().Kind != shimast.KindImportKeyword {
		return ""
	}

	specifier := specifierOf(node)
	if specifier == nil || !isTextLiteral(specifier) {
		return ""
	}

	switch outerParent(node).parent.Kind {
	case shimast.KindAwaitExpression, shimast.KindExpressionStatement, shimast.KindVoidExpression:
		return ""
	default:
		return skipOuter(specifier).Text()
	}
}

// packageUsedWhole is the specifier of the package whose object an expression hands to code that can change it,
// or "".
func (analyzer *Analyzer) packageUsedWhole(node *shimast.Node) string {
	if !isVariableRead(node) && node.Kind != shimast.KindAwaitExpression && !isMemberAccess(node) ||
		isReadAsObject(node) {
		return ""
	}

	follower := &importFollower{
		analyzer: analyzer, followed: map[exportedName]bool{}, again: analyzer.packages.again,
	}

	found := follower.expression(node)
	if found == nil || found.module != nil || !analyzer.isWholeObject(node, found) {
		return ""
	}

	return found.ofPackage.specifier
}

// isWholeObject reports whether an imported value is an object with functions of a package, and
// not one of the functions. A function with members is both.
func (analyzer *Analyzer) isWholeObject(node *shimast.Node, found *importedValue) bool {
	return found.ofPackage.member == "" &&
		(found.ofPackage.exported == "" || found.ofPackage.exported == defaultExport) &&
		(!analyzer.isCallable(node) ||
			len(analyzer.checker.GetPropertiesOfType(analyzer.checker.GetTypeAtLocation(node))) > settings.EmptyLength)
}

// isReadAsObject reports whether the place of an expression reads a member of it, calls it, asks
// what it is, or gives it another name that is followed.
func isReadAsObject(node *shimast.Node) bool {
	place := placeOf(node)
	parent := place.Parent

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return parent.Expression() == place && accessedName(parent) != nil && !isWritten(parent)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return parent.Expression() == place
	case shimast.KindBinaryExpression:
		return isQuestion(parent.AsBinaryExpression().OperatorToken.Kind)
	case shimast.KindVariableDeclaration:
		return parent.Name() == place || isConstantDeclaration(parent) && parent.Type() == nil
	default:
		return slices.Contains([]shimast.Kind{
			shimast.KindAwaitExpression, shimast.KindExpressionStatement, shimast.KindTypeOfExpression,
			shimast.KindTypeQuery, shimast.KindExportAssignment, shimast.KindQualifiedName,
		}, parent.Kind)
	}
}

// isQuestion reports whether an operator only asks what its values are.
func isQuestion(operator shimast.Kind) bool {
	return isComparison(operator) || operator == shimast.KindInKeyword || operator == shimast.KindInstanceOfKeyword
}
