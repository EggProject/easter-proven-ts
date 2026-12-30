package analyze

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The types of an installed package say what somebody wrote down, not what its
// JavaScript does. This file finds the functions of packages that the project
// calls and the files that can run for them, and loads this JavaScript as a program
// of its own, without the types: TypeScript takes a declaration file in place of
// the JavaScript beside it. packagefunctions.go proves the functions.

// packageFunction is a function of an installed package that the project calls by
// the name of an import, whose declared result is a number, text or boolean.
type packageFunction struct {
	// declaration is the signature in the types of the package.
	declaration *shimast.Node
	returns     *shape
	// unstated gives the conditions that every file proves although the declared type
	// states none. The first call asks the solver. It is nil when there can be none.
	unstated func() []*Contract
	// name is the exported name.
	name string
	// member is the name in the default export, as in prices.priceOf after import prices
	// from "prices", or "".
	member string
	// packageName is the package that the import names, and folder the one it is in.
	packageName string
	folder      string
	// unread says why nobody can tell which files run, or is "".
	unread string
	// missing says why a file that can run beside the readable ones is not read, or is "".
	missing string
	// running are the paths of the files that can run, one for each condition of
	// "exports" and each field that a bundler reads.
	running []string
	// hasUnread reports whether a file that can run is there without being read, so that it
	// can be right.
	hasUnread bool
}

// packageFunctionName is the signature and the name of a function of a package.
type packageFunctionName struct {
	declaration  *shimast.Node
	name, member string
}

// otherFiles says which files of a package can run in the place of the loaded ones.
type otherFiles struct {
	// unread is why nobody can tell what the loaded files show, or "".
	unread string
	// replaced is why a bundler takes other files where Node.js runs the loaded ones, or "".
	replaced string
}

// packageCode holds the functions of installed packages that a project calls.
type packageCode struct {
	// named are the functions by their signature, so that add compares only those of one name.
	named map[packageFunctionName][]*packageFunction
	// called are the functions by their call.
	called map[*shimast.Node]*packageFunction
	// digests are the SHA-256 digests of the files of the packages that the proofs rest
	// on, by their paths.
	digests map[string]string
	// otherFiles are the results of whyOtherFilesRun by the folder of the package.
	otherFiles map[string]otherFiles
	// changeable are the folders with the answer of canBeChanged.
	changeable map[string]bool
	// files are the files of the program of the packages in each folder of a called package.
	files map[string][]*shimast.SourceFile
	// again are the names that the modules of the project take from others with export *.
	again map[*shimast.Symbol]exportsAgain
	// misread are the files with another text than the one that TypeScript read.
	misread map[string]bool
	// unproven are the notes of noteUnproven.
	unproven []string
	// functions are the functions in the order of their first call.
	functions []*packageFunction
}

// provePackageCode compares the results of the functions of installed packages that
// the project calls with the JavaScript that runs.
func (analyzer *Analyzer) provePackageCode() error {
	analyzer.packages = analyzer.calledPackageCode()

	running := analyzer.runningPackageFiles()

	program, notLoaded := analyzer.loadPackageCode(running)

	var packaged *Analyzer
	if program != nil {
		packaged = New(program, analyzer.workingDirectory, analyzer.options, analyzer.solver)
		analyzer.packages.addFiles(program)
	}

	for _, function := range analyzer.packages.functions {
		function.unread = cmp.Or(function.unread, notLoaded.reason)

		analyzer.provePackageFunction(packaged, function)
	}

	if packaged != nil {
		packaged.solver = analyzer.solver.WithLimit(settings.UnstatedConditionLimit)
	}

	analyzer.restsOnResolution()

	return closePackageCode(program)
}

// restsOnResolution notes the files that decided which files of the packages run: each
// package.json, and those that were looked for and are not there, because one that comes
// later can run in the place of a proven one.
func (analyzer *Analyzer) restsOnResolution() {
	places := analyzer.packages.calledFolders()
	manifests := analyzer.projectFiles.manifests

	for folder := range manifests.choosing {
		analyzer.packages.restsOnManifest(manifests, folder)
	}

	for folder := range manifests.known {
		if len(foldersAround(folder, places)) > settings.EmptyLength {
			analyzer.packages.restsOnManifest(manifests, folder)
		}
	}

	analyzer.restsOnNearerFolders(places)

	analyzer.restsOnAbsentFiles(places)
}

func (analyzer *Analyzer) restsOnAbsentFiles(places map[string]bool) {
	for key := range analyzer.projectFiles.manifests.absent.Range {
		if name, isText := key.(string); isText && isOfPlace(name, places) && !folderExists(analyzer.program, name) {
			analyzer.packages.digests[name] = ""
		}
	}
}

// isOfPlace reports whether a file lies in one of some folders, or can run in the place of
// one: node_modules/prices.web.js in that of node_modules/prices.
func isOfPlace(name string, places map[string]bool) bool {
	if len(foldersAround(name, places)) > settings.EmptyLength {
		return true
	}

	for path.Ext(name) != "" {
		name = strings.TrimSuffix(name, path.Ext(name))
		if places[name] {
			return true
		}
	}

	return false
}

// restsOnNearerFolders notes that no other copy of a called package is nearer to a file that
// imports it, also to the JavaScript in the folder of outDir, and adds the folders where one
// would be. An installed package always has a package.json.
func (analyzer *Analyzer) restsOnNearerFolders(places map[string]bool) {
	names := map[string]bool{}
	for _, function := range analyzer.packages.functions {
		names[function.packageName] = true
	}

	for _, module := range analyzer.importedPackages(names) {
		for folder := range foldersOfModules(module) {
			if folderExists(analyzer.program, folder) {
				break
			}

			places[folder] = true
			analyzer.packages.digests[path.Join(folder, settings.PackageFile)] = ""
		}
	}
}

// calledFolders are the folders of the packages whose functions the project calls.
func (code *packageCode) calledFolders() map[string]bool {
	folders := map[string]bool{}
	for _, function := range code.functions {
		folders[function.folder] = true
	}

	delete(folders, "")

	return folders
}

// addFiles notes the files of the program of the packages by the called folders around them.
func (code *packageCode) addFiles(program *driver.Program) {
	called := code.calledFolders()

	for _, file := range program.SourceFiles() {
		for _, folder := range foldersAround(string(file.FileName()), called) {
			code.files[folder] = append(code.files[folder], file)
		}
	}
}

// restsOnManifest notes the package.json that was read in a folder, or that it has none.
func (code *packageCode) restsOnManifest(manifests *packageManifests, folder string) {
	name := path.Join(folder, settings.PackageFile)

	if text, exists := manifests.texts[folder]; exists {
		code.rests(name, text)
	} else {
		code.digests[name] = ""
	}
}

// runningPackageFiles are the files that can run for the functions, and for every other
// import of their packages, because each of them can change the exports of the others.
func (analyzer *Analyzer) runningPackageFiles() []string {
	names, files := map[string]bool{}, map[string]bool{}

	for _, function := range analyzer.packages.functions {
		if function.unread == "" {
			names[function.packageName] = true

			addAll(files, function.running)
		}
	}

	if len(names) == settings.EmptyLength {
		return nil
	}

	for _, module := range analyzer.importedPackages(names) {
		addAll(files, analyzer.filesOfImport(module))
	}

	return slices.Sorted(maps.Keys(files))
}

// importedPackages are the imports of the project that name one of some packages, each one
// once.
func (analyzer *Analyzer) importedPackages(names map[string]bool) []*importedModule {
	modules := map[string]*importedModule{}

	for _, file := range analyzer.program.SourceFiles() {
		if !analyzer.isProjectFile(file) {
			continue
		}

		for _, specifier := range file.Imports() {
			analyzer.projectFiles.manifests.addModules(modules, file, specifier.Text())
		}
	}

	maps.DeleteFunc(modules, func(_ string, module *importedModule) bool { return !names[module.packageName] })

	return slices.Collect(maps.Values(modules))
}

// addModules adds what a specifier in a file names, once for each folder of the file.
func (manifests *packageManifests) addModules(
	modules map[string]*importedModule, importing *shimast.SourceFile, specifier string,
) {
	for _, module := range manifests.importedModules(importing, specifier) {
		// A name such as #shop stands for one module under each condition.
		modules[strings.Join([]string{module.folder, specifier, module.name}, "\n")] = module
	}
}

func addAll(set map[string]bool, names []string) {
	for _, name := range names {
		set[name] = true
	}
}

// filesOfImport are the JavaScript files that an import of an installed package can run.
func (analyzer *Analyzer) filesOfImport(module *importedModule) []string {
	manifests := analyzer.projectFiles.manifests

	folders := manifests.packageFolders(module)
	if len(folders) == settings.EmptyLength {
		return nil
	}

	files := manifests.runningFiles(folders[settings.FirstElement], module)

	return slices.DeleteFunc(files, func(name string) bool {
		return !isJavaScript(name) || !manifests.hasFile(name)
	})
}

func newPackageCode() *packageCode {
	return &packageCode{
		called: map[*shimast.Node]*packageFunction{}, functions: nil, digests: map[string]string{}, unproven: nil,
		otherFiles: map[string]otherFiles{}, changeable: map[string]bool{}, misread: map[string]bool{},
		named: map[packageFunctionName][]*packageFunction{}, files: map[string][]*shimast.SourceFile{},
		again: map[*shimast.Symbol]exportsAgain{},
	}
}

// calledPackageCode finds the functions of installed packages that the project calls, also
// under another name (importOf).
func (analyzer *Analyzer) calledPackageCode() *packageCode {
	code := newPackageCode()
	known := map[calledName]*packageFunction{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindCallExpression {
			analyzer.addCall(code, known, node)
		}

		node.ForEachChild(visit)

		return false
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			visit(file.AsNode())
		}
	}

	return code
}

// defaultExport is the name of the default export of a module.
const defaultExport = "default"

// importedName is a name that an import gives in a file. exported is the name in the
// module, or "" for the object with all of them, as in import * as prices.
type importedName struct {
	identifier *shimast.Node
	exported   string
}

// importedNames are the names that the import with a specifier gives.
func importedNames(specifier *shimast.Node) []importedName {
	declaration := specifier.Parent
	if declaration == nil || declaration.Kind != shimast.KindImportDeclaration ||
		declaration.AsImportDeclaration().ImportClause == nil {
		return nil
	}

	var names []importedName

	clause := declaration.AsImportDeclaration().ImportClause
	if name := clause.Name(); name != nil {
		names = append(names, importedName{identifier: name, exported: defaultExport})
	}

	bindings := clause.AsImportClause().NamedBindings

	switch {
	case bindings == nil:
		return names
	case bindings.Kind == shimast.KindNamespaceImport:
		return append(names, importedName{identifier: bindings.Name(), exported: ""})
	default:
		return append(names, namesInBraces(bindings.Elements())...)
	}
}

// namesInBraces are the names of an import such as { priceOf, size as sizeOf }.
func namesInBraces(elements []*shimast.Node) []importedName {
	names := make([]importedName, settings.EmptyLength, len(elements))

	for _, one := range elements {
		names = append(names, importedName{
			identifier: one.Name(), exported: cmp.Or(one.PropertyName(), one.Name()).Text(),
		})
	}

	return names
}

// add adds a function, or returns the same one that files of another folder import.
func (code *packageCode) add(function *packageFunction) *packageFunction {
	name := packageFunctionName{declaration: function.declaration, name: function.name, member: function.member}

	same := slices.IndexFunc(code.named[name], func(known *packageFunction) bool {
		return known.unread == function.unread && known.missing == function.missing &&
			slices.Equal(known.running, function.running)
	})
	if same != notFound {
		return code.named[name][same]
	}

	code.functions = append(code.functions, function)
	code.named[name] = append(code.named[name], function)

	return function
}

// calledName is a name of a package that a call calls, and the signature that it has there.
type calledName struct {
	declaration *shimast.Node
	imported    packageImport
}

// addCall adds a call of a name of a package that is not excluded, when the types of the
// package say that it gives a number, text or boolean.
func (analyzer *Analyzer) addCall(
	code *packageCode, known map[calledName]*packageFunction, call *shimast.Node,
) {
	imported, isImported := analyzer.importOf(code, call.Expression())
	if !isImported || analyzer.options.Excluded(newImportedModule("", imported.specifier).packageName) {
		return
	}

	declaration, returns := analyzer.packageSignature(call)
	if declaration == nil {
		return
	}

	name := calledName{imported: imported, declaration: declaration}
	if known[name] == nil {
		known[name] = code.add(analyzer.newPackageFunction(imported, declaration, returns))
	}

	code.called[call] = known[name]
}

// packageSignature returns the declaration of the function of an installed package
// that a call calls, and its result, or nil when the function has several
// signatures, belongs to an excluded package, or gives no number, text or boolean.
func (analyzer *Analyzer) packageSignature(call *shimast.Node) (*shimast.Node, *shape) {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || signature.Declaration().Type() == nil {
		return nil, nil
	}

	declaration := signature.Declaration()
	if !analyzer.isOfForeignPackage(declaration) {
		return nil, nil
	}

	callee := analyzer.checker.GetTypeAtLocation(skipOuter(call.Expression()))
	if len(analyzer.checker.GetSignaturesOfType(callee, shimchecker.SignatureKindCall)) != singleDeclaration {
		return nil, nil
	}

	returns := analyzer.shapeOf(declaration.Type())
	if inner, _ := optionalInner(returns); inner.kind != shapeScalar {
		return nil, nil
	}

	return declaration, returns
}

// isOfForeignPackage reports whether a declaration stands in the types of an installed
// package that is neither excluded nor a part of the project.
func (analyzer *Analyzer) isOfForeignPackage(declaration *shimast.Node) bool {
	file := sourceFileOf(declaration)
	name := string(file.FileName())
	_, isInstalled := installedPackage(name)

	return isInstalled && file.IsDeclarationFile && !isStandardLibraryFile(file) && !analyzer.isProjectFile(file) &&
		analyzer.excludedPackage(declaration) == "" &&
		!analyzer.projectFiles.isOwnFolder(path.Dir(realPath(analyzer.program, name)))
}

func (analyzer *Analyzer) newPackageFunction(
	imported packageImport,
	declaration *shimast.Node,
	returns *shape,
) *packageFunction {
	module := newImportedModule(path.Dir(string(imported.importing.FileName())), imported.specifier)
	function := &packageFunction{
		declaration: declaration, returns: returns,
		name: imported.exported, member: imported.member, packageName: module.packageName, folder: "",
		unread: "", missing: "", hasUnread: false, running: nil, unstated: nil,
	}

	types, _ := installedPackage(string(sourceFileOf(declaration).FileName()))
	if module.packageName == "" || types != module.packageName && withTypesIn(types) != module.packageName {
		function.unread = fmt.Sprintf("the types come from %s and the import names %q", types, imported.specifier)

		return function
	}

	manifests := analyzer.projectFiles.manifests
	folders := manifests.foldersOfPackage(imported.importing, imported.specifier)
	function.unread = cmp.Or(
		analyzer.whyProjectChooses(imported.importing, module), whyRunnersDiffer(module, folders),
	)

	if function.unread == "" {
		manifests.readPackage(function, folders[settings.FirstElement], module)
	}

	return function
}

// readPackage reads the files of a package that run for an import of it.
func (manifests *packageManifests) readPackage(function *packageFunction, folder string, module *importedModule) {
	function.folder = folder
	manifests.readFiles(function, manifests.runningFiles(folder, module))

	// require goes on to the next folder further up when the nearest one lacks the file.
	function.hasUnread = function.hasUnread ||
		function.missing != "" && len(manifests.packageFolders(module)) > singleFolder

	if manifests.fields(folder) == nil && function.unread == "" {
		function.unread = "its package.json cannot be read"
	}
}

// whyProjectChooses says how a project gives the name of a package to other files, or is "". It
// asks "paths" of tsconfig.json, which esbuild and Bun follow, and the fields of each
// package.json around the file that imports the package, such as "browser" and the "alias" of Parcel.
func (analyzer *Analyzer) whyProjectChooses(importing *shimast.SourceFile, module *importedModule) string {
	if len(analyzer.placesInPaths(importing, module.name)) > settings.EmptyLength {
		return "\"paths\" of tsconfig.json leads to a file of the package"
	}

	for _, searched := range analyzer.projectFiles.manifests.importedModules(importing, module.name) {
		for folder := range foldersAbove(searched.folder) {
			if analyzer.projectFiles.manifests.replacesPackage(folder, module.packageName) {
				return "a package.json of the project puts another file in the place of the package"
			}
		}
	}

	return ""
}

// whyRunnersDiffer says why not every runner takes a module from the one folder of its package
// that the plugin reads, or is "".
func whyRunnersDiffer(module *importedModule, folders []string) string {
	switch {
	case isModuleOfRunner(module.name):
		return "a runner has a module of its own with this name"
	case len(folders) != singleFolder || !module.isPlain() || namesFolder(module.name):
		return "not every runner finds the package in the same place"
	default:
		return ""
	}
}

// singleFolder is the number of folders of a package that every runner finds in one place.
const singleFolder = 1

// foldersOfPackage are the folders in which the runners of a file, and of the JavaScript
// that TypeScript writes for it, find a package.
func (manifests *packageManifests) foldersOfPackage(importing *shimast.SourceFile, specifier string) []string {
	var found []string

	known := map[string]bool{}

	for _, module := range manifests.importedModules(importing, specifier) {
		folders := manifests.packageFolders(module)
		if len(folders) == settings.EmptyLength {
			continue
		}

		found = append(found, manifests.nearerFiles(module)...)

		nearest := folders[settings.FirstElement]
		if actual := realPath(manifests.program, nearest); !known[actual] {
			known[actual] = true

			found = append(found, nearest)
		}
	}

	return found
}

// nearerFiles are the places nearer than the folder of a package where a file has its name,
// such as src/node_modules/prices.js, which require and bundlers take first.
func (manifests *packageManifests) nearerFiles(module *importedModule) []string {
	var found []string

	for folder := range foldersOfModules(module) {
		if folderExists(manifests.program, folder) {
			break
		}

		if manifests.isFile(folder) || len(manifests.filesOfTools(folder)) > settings.EmptyLength {
			found = append(found, folder)
		}
	}

	return found
}

// byteOrderMark can stand before the text of a file, and TypeScript leaves it out.
const byteOrderMark = "\ufeff"

// rests notes the digest of a file that the proofs rest on, so that a bundler that keeps
// results runs the plugin again when the file changes. It reports whether the file still has
// the text that was read, which has no byte order mark, and is written in UTF-8. After a
// change, also when the file is gone, it notes the digest of what was read, so that the next
// run sees it.
func (code *packageCode) rests(name, text string) bool {
	content, readError := os.ReadFile(filepath.FromSlash(name))
	isRead := readError == nil && strings.TrimPrefix(string(content), byteOrderMark) == text

	if !isRead {
		content = []byte(text)
	}

	code.digests[name] = fmt.Sprintf("%x", sha256.Sum256(content))

	return isRead && utf8.Valid(content)
}

// runningFiles returns the paths of the files that an import of an installed package
// can run in any program.
func (manifests *packageManifests) runningFiles(folder string, module *importedModule) []string {
	var files []string

	fields := manifests.fields(folder)

	// Without the field a file has to be there. A bundler that does not follow the field, as
	// Parcel by default, takes one when there is one.
	files = manifests.filesFor(path.Join(folder, module.inPackage))
	if hasExports(fields) {
		files = slices.DeleteFunc(files, func(name string) bool { return name == "" })

		for _, target := range manifests.targetsOf(folder, fields["exports"], entryOf(module.inPackage)) {
			files = append(files, path.Join(folder, target))
		}
	}

	slices.Sort(files)

	return slices.Compact(files)
}

// readFiles gives a function the files of its package that can run. One whose code cannot
// be read, or whose name not every runner reads in the same way, is missing.
func (manifests *packageManifests) readFiles(function *packageFunction, files []string) {
	for _, file := range files {
		switch {
		case !isPlainPath(strings.TrimPrefix(file, function.folder+separator)):
			function.missing, function.hasUnread = "tools take different files for "+path.Base(file), true
		case !manifests.hasFile(file):
			function.missing = "a file that its package.json names is not there"
		case !isJavaScript(file):
			function.missing, function.hasUnread = path.Base(file)+" is no JavaScript", true
		case !isInFolder(file, function.folder):
			function.missing, function.hasUnread = path.Base(file)+" lies outside of the package", true
		default:
			function.running = append(function.running, file)
		}
	}

	if len(function.running) == settings.EmptyLength {
		function.unread = cmp.Or(function.missing, "its package.json names no file that runs")
	}
}

// isJavaScript reports whether a path has an extension that every runner reads as
// JavaScript.
func isJavaScript(name string) bool {
	return slices.Contains([]string{javaScriptExtension, moduleExtension, commonExtension}, path.Ext(name))
}

// packageCodeFiles is a file system without the TypeScript files outside of the
// library of TypeScript, so that an import finds the JavaScript, and without the
// folders node_modules, so that the program reads only the files of the packages that
// their own relative imports name.
type packageCodeFiles struct {
	shimvfs.FS

	// absent is that of packageManifests.
	absent *sync.Map
}

// FileExists reports whether a file exists that is no TypeScript.
func (files packageCodeFiles) FileExists(name shimtspath.RootedFilePath) bool {
	if isHiddenFromPackages(string(name)) {
		return false
	}

	exists := files.FS.FileExists(name)
	if !exists {
		files.absent.Store(string(name), true)
	}

	return exists
}

// ReadFile reads a file that is no TypeScript.
func (files packageCodeFiles) ReadFile(name shimtspath.RootedFilePath) (string, bool) {
	if isHiddenFromPackages(string(name)) {
		return "", false
	}

	return files.FS.ReadFile(name)
}

// DirectoryExists reports whether a folder exists that is no node_modules.
func (files packageCodeFiles) DirectoryExists(name shimtspath.RootedDirectoryPath) bool {
	return path.Base(string(name)) != settings.NodeModules && files.FS.DirectoryExists(name)
}

func isHiddenFromPackages(name string) bool {
	return !strings.HasPrefix(name, bundledPrefix) &&
		slices.Contains([]string{
			typeScriptExtension, typeScriptMarkupExtension, typeScriptModuleExtension, typeScriptCommonExtension,
		}, path.Ext(name))
}

// loadPackageCode loads JavaScript of installed packages as a program of its own, or
// returns nil when there is none, and the cause when TypeScript cannot load it.
func (analyzer *Analyzer) loadPackageCode(running []string) (*driver.Program, packageDoubt) {
	if len(running) == settings.EmptyLength {
		return nil, packageDoubt{location: "", reason: ""}
	}

	const newest = "esnext"

	configuration, encodeError := json.Marshal(map[string]any{
		"files": running,
		"compilerOptions": map[string]any{
			"allowJs": true, "noEmit": true, "types": []string{}, "lib": []string{newest, "dom"},
			"target": newest, "module": newest, "moduleResolution": "bundler",
			"maxNodeModuleJsDepth": settings.DeepestPackageImport,
		},
	})
	if encodeError != nil {
		return nil, whyNotLoaded(nil, encodeError)
	}

	place := path.Join(analyzer.workingDirectory, settings.PackageCodeConfiguration)
	overlay := driver.NewOverlayFS(packageCodeFiles{
		FS: driver.DefaultFS(), absent: analyzer.projectFiles.manifests.absent,
	})
	overlay.Set(place, string(configuration))

	var loadOptions driver.LoadProgramOptions

	// The arguments and the plugins of the command are for the project.
	loadOptions.FS, loadOptions.TsgoArgs, loadOptions.LinkedPlugins = overlay, []string{}, &[]driver.PluginEntry{}

	program, problems, loadError := withoutSnapshot(func() (*driver.Program, []driver.Diagnostic, error) {
		return driver.LoadProgram(analyzer.workingDirectory, place, loadOptions)
	})

	if loadError != nil || len(problems) > settings.EmptyLength {
		return nil, whyNotLoaded(problems, errors.Join(loadError, closePackageCode(program)))
	}

	analyzer.packages.restsOn(program)

	return program, packageDoubt{location: "", reason: ""}
}

// whyNotLoaded is the reason for which no code of a package is read.
func whyNotLoaded(problems []driver.Diagnostic, loadError error) packageDoubt {
	reasons := make([]string, settings.EmptyLength, len(problems))
	for index := range problems {
		reasons = append(reasons, problems[index].Message)
	}

	if loadError != nil {
		reasons = append(reasons, loadError.Error())
	}

	return packageDoubt{
		location: "", reason: "TypeScript cannot load the code: " + strings.Join(reasons, "; "),
	}
}

// withoutSnapshot loads a program that neither reads that document nor writes into it:
// there the TypeScript files exist that packageCodeFiles hides.
func withoutSnapshot(
	load func() (*driver.Program, []driver.Diagnostic, error),
) (*driver.Program, []driver.Diagnostic, error) {
	document := os.Getenv(settings.CompilationSnapshot)
	if document == "" {
		return load()
	}

	unsetError := os.Unsetenv(settings.CompilationSnapshot)
	if unsetError != nil {
		return nil, nil, fmt.Errorf("the environment variable cannot be removed: %w", unsetError)
	}

	program, problems, loadError := load()

	return program, problems, errors.Join(loadError, os.Setenv(settings.CompilationSnapshot, document))
}

// restsOn notes the digests of all files of a program of packages, and those that are no
// longer the ones that TypeScript read.
func (code *packageCode) restsOn(program *driver.Program) {
	for _, file := range program.TSProgram.SourceFiles() {
		if name := string(file.FileName()); !isStandardLibraryFile(file) && !code.rests(name, file.Text()) {
			code.misread[name] = true
		}
	}
}

// closePackageCode releases the program of the packages.
func closePackageCode(program *driver.Program) error {
	if program == nil {
		return nil
	}

	closeError := program.Close()
	if closeError != nil {
		return fmt.Errorf("the program of the packages cannot be closed: %w", closeError)
	}

	return nil
}

// noteUnproven notes that the declared result of a function of a package stays
// believed, because its code does not prove it.
func (analyzer *Analyzer) noteUnproven(function *packageFunction, location, reason string) {
	analyzer.packages.unproven = append(analyzer.packages.unproven, fmt.Sprintf(
		"%s of the package %s at %s: %s",
		cmp.Or(function.member, function.name), function.packageName, location, reason,
	))
}
