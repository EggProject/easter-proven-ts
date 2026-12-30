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
	// loading are the first files that load something from a folder of a package, by the folder,
	// and the folder of the package that such a file belongs to.
	loading map[string][]string
	// changed are the packages whose object the project uses for more than reading a member,
	// with the first place.
	changed map[string]string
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

	for _, name := range loads.loading[function.folder] {
		if !isInFolder(name, function.folder) {
			return analyzer.relativePath(name) +
				" loads the package, which is no ES module, and can change its exports"
		}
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
		packageLoads: &packageLoads{loading: map[string][]string{}, changed: map[string]string{}, unknown: ""},
		analyzer:     analyzer, seen: map[string]bool{}, files: nil,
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

	for _, specifier := range file.Imports() {
		if !importsOnlyTypes(specifier) {
			reader.addModules(reader.analyzer.projectFiles.manifests.importedModules(file, specifier.Text()), "")
		}
	}

	if !file.IsDeclarationFile {
		reader.readUnknownLoads(file)
	}
}

// addModules adds the files that can run for modules. from is the file of a package that loads
// them, or "" for one of the project.
func (reader *loadReader) addModules(modules []*importedModule, from string) {
	for _, module := range modules {
		reader.addFiles(reader.filesOf(module), from)
	}
}

// filesOf are the files that can run for a module, none for one that a runner brings itself.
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
	}

	return files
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
	if folder, isInstalled := installedFolder(name); isInstalled && from != "" && !isInFolder(from, folder) {
		reader.loading[folder] = append(reader.loading[folder], from)
	}

	if isJavaScript(name) && !reader.seen[name] {
		reader.seen[name] = true
		reader.files = append(reader.files, name)
	}
}

// readFile adds what a file of a package loads. The proofs rest on its text.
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

	for _, specifier := range reader.readUnknownLoads(file) {
		reader.addModules(reader.modulesFrom(path.Dir(name), specifier), name)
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
		case specifier != nil && isTextLiteral(specifier):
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

func isLoader(callee *shimast.Node) bool {
	return callee.Kind == shimast.KindImportKeyword || hasName(callee, requireName)
}

// loadsByOtherWay reports whether a name can lead to a module in another way than by a call that
// states it: require that is handed on, a loader that is made, and the modules that were loaded.
func loadsByOtherWay(node *shimast.Node) bool {
	if node.Kind != shimast.KindIdentifier {
		return false
	}

	parent := node.Parent
	isMember := parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == node

	switch node.Text() {
	case requireName:
		if isMember {
			return hasName(parent.Expression(), moduleName)
		}

		return !isHarmlessRequire(node, parent)
	case "createRequire", "mainModule", "_load", "_cache":
		return true
	case "children", "parent", "constructor":
		return isMember && hasName(parent.Expression(), moduleName)
	default:
		return false
	}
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
		name := cmp.Or(newImportedModule("", requiredName(node)).packageName, analyzer.packageUsedWhole(node))
		if name != "" && changed[name] == "" {
			changed[name] = analyzer.location(file, node)
		}

		return node.ForEachChild(visit)
	}

	file.AsNode().ForEachChild(visit)
}

// packageUsedWhole is the package whose object an expression hands to code that can change it,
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

	return newImportedModule("", found.ofPackage.specifier).packageName
}

// isWholeObject reports whether an imported value is an object with functions of a package, and
// not one of the functions.
func (analyzer *Analyzer) isWholeObject(node *shimast.Node, found *importedValue) bool {
	return found.ofPackage.member == "" &&
		(found.ofPackage.exported == "" || found.ofPackage.exported == defaultExport) &&
		!analyzer.isCallable(node)
}

// isReadAsObject reports whether the place of an expression reads a member of it, or gives it
// another name that is followed.
func isReadAsObject(node *shimast.Node) bool {
	place := placeOf(node)
	parent := place.Parent

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return parent.Expression() == place && accessedName(parent) != nil && !writesMember(parent)
	case shimast.KindVariableDeclaration:
		return parent.Name() == place || isConstantDeclaration(parent) && parent.Type() == nil
	case shimast.KindAwaitExpression, shimast.KindExpressionStatement, shimast.KindTypeOfExpression,
		shimast.KindExportAssignment, shimast.KindQualifiedName:
		return true
	default:
		return false
	}
}

// writesMember reports whether the place of a member gives it another value or removes it.
func writesMember(member *shimast.Node) bool {
	_, isWritten := writtenValue(member)

	return isWritten || placeOf(member).Parent.Kind == shimast.KindDeleteExpression
}
