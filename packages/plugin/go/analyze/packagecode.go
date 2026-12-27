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
	// call is the first call in the project.
	call *shimast.Node
	// declaration is the signature in the types of the package.
	declaration *shimast.Node
	returns     *shape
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
	// conditions are the conditions that every file proves although the declared
	// type states none.
	conditions []*Contract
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
	// called are the functions by their call.
	called map[*shimast.Node]*packageFunction
	// digests are the SHA-256 digests of the files of the packages that the proofs rest
	// on, by their paths.
	digests map[string]string
	// otherFiles are the results of whyOtherFilesRun by the folder of the package.
	otherFiles map[string]otherFiles
	// misread are the files with another text than the one that TypeScript read.
	misread map[string]bool
	// unproven are the notes of noteUnproven.
	unproven []string
	// functions are the functions in the order of their first call.
	functions []*packageFunction
}

// provePackageCode compares the results of the functions of installed packages that
// the project calls with the JavaScript that runs.
func (analyzer *Analyzer) provePackageCode() {
	analyzer.packages = analyzer.calledPackageCode()

	running := analyzer.runningPackageFiles()

	program := analyzer.loadPackageCode(running)
	if program != nil {
		defer analyzer.closePackageCode(program)
	}

	var packaged *Analyzer
	if program != nil {
		packaged = New(program, analyzer.workingDirectory, analyzer.options, analyzer.solver)
	}

	for _, function := range analyzer.packages.functions {
		analyzer.provePackageFunction(program, packaged, function)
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
		if analyzer.isProjectFile(file) {
			folder := path.Dir(string(file.FileName()))

			for _, specifier := range file.Imports() {
				modules[folder+"\n"+specifier.Text()] = newImportedModule(folder, specifier.Text())
			}
		}
	}

	maps.DeleteFunc(modules, func(_ string, module *importedModule) bool { return !names[module.packageName] })

	return slices.Collect(maps.Values(modules))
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
		return !isJavaScript(name) || !fileExists(manifests.program, name)
	})
}

func newPackageCode() *packageCode {
	return &packageCode{
		called: map[*shimast.Node]*packageFunction{}, functions: nil, digests: map[string]string{}, unproven: nil,
		otherFiles: map[string]otherFiles{}, misread: map[string]bool{},
	}
}

// calledPackageCode finds the functions of installed packages that the project
// calls by the name of an import.
func (analyzer *Analyzer) calledPackageCode() *packageCode {
	code := newPackageCode()
	known := map[packageImport]*packageFunction{}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			for _, specifier := range file.Imports() {
				analyzer.addImport(code, known, file, specifier)
			}
		}
	}

	return code
}

// addImport adds the calls of the names that an import of a package gives that is not
// excluded.
func (analyzer *Analyzer) addImport(
	code *packageCode,
	known map[packageImport]*packageFunction,
	file *shimast.SourceFile,
	specifier *shimast.Node,
) {
	if analyzer.options.Excluded(newImportedModule("", specifier.Text()).packageName) {
		return
	}

	for _, name := range importedNames(specifier) {
		analyzer.addCalls(code, known, file, specifier, name)
	}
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

// packageImport is a name that the files of a folder import with a specifier.
type packageImport struct {
	folder    string
	specifier string
	exported  string
	member    string
}

// add adds a function, or returns the same one that files of another folder import.
func (code *packageCode) add(function *packageFunction) *packageFunction {
	same := slices.IndexFunc(code.functions, func(known *packageFunction) bool {
		return known.declaration == function.declaration &&
			known.name == function.name && known.member == function.member &&
			known.unread == function.unread && known.missing == function.missing &&
			slices.Equal(known.running, function.running)
	})
	if same != notFound {
		return code.functions[same]
	}

	code.functions = append(code.functions, function)

	return function
}

// addCalls adds the calls of an imported name.
func (analyzer *Analyzer) addCalls(
	code *packageCode,
	known map[packageImport]*packageFunction,
	file *shimast.SourceFile,
	specifier *shimast.Node,
	name importedName,
) {
	imported := analyzer.checker.GetSymbolAtLocation(name.identifier)

	for _, identifier := range analyzer.identifiersOf(file)[name.identifier.Text()] {
		called := calledThrough(identifier, name.exported)
		if called.call == nil || analyzer.checker.GetSymbolAtLocation(identifier) != imported {
			continue
		}

		key := packageImport{
			folder: path.Dir(string(file.FileName())), specifier: specifier.Text(), exported: called.exported,
			member: called.member,
		}
		analyzer.addCall(code, known, key, called.call)
	}
}

// addCall adds one call, when the types of the package say that it gives a number, text
// or boolean.
func (analyzer *Analyzer) addCall(
	code *packageCode, known map[packageImport]*packageFunction, key packageImport, call *shimast.Node,
) {
	declaration, returns := analyzer.packageSignature(call)
	if declaration == nil {
		return
	}

	if known[key] == nil {
		known[key] = code.add(analyzer.newPackageFunction(code, key, call, declaration, returns))
	}

	code.called[call] = known[key]
}

// importedCall is a call of an exported name, or of a member of the default export.
type importedCall struct {
	call     *shimast.Node
	exported string
	member   string
}

// calledThrough returns the call whose callee is an imported name, or a member of
// the object with all names or of the default export, and the exported name; nil for
// every other use.
func calledThrough(identifier *shimast.Node, exported string) importedCall {
	callee, member := identifier, ""

	if parent := identifier.Parent; (exported == "" || exported == defaultExport) &&
		parent.Kind == shimast.KindPropertyAccessExpression && parent.Expression() == identifier &&
		parent.Name().Kind == shimast.KindIdentifier {
		callee, member = parent, parent.Name().Text()
	}

	if exported == "" {
		exported, member = member, ""
	}

	for callee.Parent.Kind == shimast.KindParenthesizedExpression {
		callee = callee.Parent
	}

	if parent := callee.Parent; parent.Kind == shimast.KindCallExpression && parent.Expression() == callee {
		return importedCall{call: parent, exported: exported, member: member}
	}

	return importedCall{call: nil, exported: "", member: ""}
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
	code *packageCode,
	imported packageImport,
	call, declaration *shimast.Node,
	returns *shape,
) *packageFunction {
	module := newImportedModule(imported.folder, imported.specifier)
	function := &packageFunction{
		call: call, declaration: declaration, returns: returns,
		name: imported.exported, member: imported.member, packageName: module.packageName, folder: "",
		unread: "", missing: "", running: nil, conditions: nil,
	}

	types, _ := installedPackage(string(sourceFileOf(declaration).FileName()))
	if module.packageName == "" || types != module.packageName && withTypesIn(types) != module.packageName {
		function.unread = fmt.Sprintf("the types come from %s and the import names %q", types, imported.specifier)

		return function
	}

	manifests := analyzer.projectFiles.manifests

	folders := manifests.packageFolders(module)
	if len(folders) == settings.EmptyLength {
		function.unread = "no folder of the package is found"

		return function
	}

	folder := folders[settings.FirstElement]
	function.folder = folder
	manifests.readFiles(function, manifests.runningFiles(folder, module))

	if !code.rests(path.Join(folder, settings.PackageFile), "") && function.unread == "" {
		function.unread = "its package.json cannot be read"
	}

	return function
}

// rests notes the digest of a file that the proofs rest on, so that a bundler that keeps
// results runs the plugin again when the file changes. It reports whether the file is
// there and still ends with the text that TypeScript read, which has no byte order mark.
func (code *packageCode) rests(name, text string) bool {
	content, readError := os.ReadFile(filepath.FromSlash(name))
	if readError != nil {
		return false
	}

	code.digests[name] = fmt.Sprintf("%x", sha256.Sum256(content))

	return strings.HasSuffix(string(content), text)
}

// runningFiles returns the paths of the files that an import of an installed package
// can run in any program.
func (manifests *packageManifests) runningFiles(folder string, module *importedModule) []string {
	var files []string

	fields := manifests.fields(folder)

	if hasExports(fields) {
		for _, target := range targetsOf(fields["exports"], entryOf(module.inPackage)) {
			files = append(files, path.Join(folder, target))
		}
	} else {
		files = manifests.filesFor(path.Join(folder, module.inPackage))
	}

	slices.Sort(files)

	return slices.Compact(files)
}

// readFiles gives a function the files of its package that can run. One whose code cannot
// be read is missing.
func (manifests *packageManifests) readFiles(function *packageFunction, files []string) {
	for _, file := range files {
		switch {
		case !fileExists(manifests.program, file):
			function.missing = "a file that its package.json names is not there"
		case !isJavaScript(file):
			function.missing = path.Base(file) + " is no JavaScript"
		case !isInFolder(file, function.folder):
			function.missing = path.Base(file) + " lies outside of the package"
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
type packageCodeFiles struct{ shimvfs.FS }

// FileExists reports whether a file exists that is no TypeScript.
func (files packageCodeFiles) FileExists(name shimtspath.RootedFilePath) bool {
	return !isHiddenFromPackages(string(name)) && files.FS.FileExists(name)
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
		slices.Contains([]string{typeScriptExtension, ".tsx", ".mts", ".cts"}, path.Ext(name))
}

// loadPackageCode loads JavaScript of installed packages as a program of its own, or
// returns nil when there is none or TypeScript cannot load it.
func (analyzer *Analyzer) loadPackageCode(running []string) *driver.Program {
	if len(running) == settings.EmptyLength {
		return nil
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
		return nil
	}

	place := path.Join(analyzer.workingDirectory, settings.PackageCodeConfiguration)
	overlay := driver.NewOverlayFS(packageCodeFiles{FS: driver.DefaultFS()})
	overlay.Set(place, string(configuration))

	var loadOptions driver.LoadProgramOptions

	// The arguments and the plugins of the command are for the project.
	loadOptions.FS, loadOptions.TsgoArgs, loadOptions.LinkedPlugins = overlay, []string{}, &[]driver.PluginEntry{}

	program, problems, loadError := withoutSnapshot(func() (*driver.Program, []driver.Diagnostic, error) {
		return driver.LoadProgram(analyzer.workingDirectory, place, loadOptions)
	})

	switch {
	case loadError != nil:
		return nil
	case len(problems) > settings.EmptyLength:
		analyzer.closePackageCode(program)

		return nil
	default:
		analyzer.packages.restsOn(program)

		return program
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

// closePackageCode releases the program of the packages. A failure leaves nothing
// that a proof rests on.
func (*Analyzer) closePackageCode(program *driver.Program) {
	if program == nil {
		return
	}

	closeError := program.Close()
	if closeError != nil {
		return
	}
}

// noteUnproven notes that the declared result of a function of a package stays
// believed, because its code does not prove it.
func (analyzer *Analyzer) noteUnproven(function *packageFunction, location, reason string) {
	analyzer.packages.unproven = append(analyzer.packages.unproven, fmt.Sprintf(
		"%s of the package %s at %s: %s",
		cmp.Or(function.member, function.name), function.packageName, location, reason,
	))
}
