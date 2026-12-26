package analyze

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The library has one function, runForever, and the plugin believes what its
// JavaScript does, because it knows the text. TypeScript only reads the
// declarations, so this file makes certain that an import runs the JavaScript
// that belongs to them: the digest is taken from every file that Node.js or a
// bundler can load for the import.

// libraryScript is the file with the JavaScript of the library.
const libraryScript = indexName + javaScriptExtension

// LibraryManifestDigest is the digest of what a package.json says, without the
// version, or "" for a text that is no JSON object. Everything else counts: a
// bundler can follow fields that Node.js does not know, such as "browser".
func LibraryManifestDigest(text string) string {
	var fields map[string]any
	if json.Unmarshal([]byte(text), &fields) != nil {
		return ""
	}

	return manifestDigest(fields)
}

// manifestDigest is LibraryManifestDigest for the fields of a package.json.
func manifestDigest(fields map[string]any) string {
	known := maps.Clone(fields)
	delete(known, "version")

	// The keys of a map are written in their order, so the order in the file does not count.
	text, encodeError := json.Marshal(known)
	if encodeError != nil {
		return ""
	}

	return LibraryDigest(string(text))
}

// checkLibraryScripts reports each import of a source that can run other
// JavaScript in the place of the library.
func (analyzer *Analyzer) checkLibraryScripts(file *shimast.SourceFile) {
	for _, specifier := range file.Imports() {
		if importsOnlyTypes(specifier) {
			continue
		}

		found := findModule(analyzer.program, file, specifier)

		switch {
		case analyzer.isLibraryFile(found.file):
			analyzer.checkLibraryScript(file, specifier, found)
		case found.file != nil && !analyzer.projectFiles.has(found.file) && !analyzer.isExcludedFile(found.file):
			analyzer.checkExportedAgain(file, specifier, found)
		default:
		}
	}
}

// checkLibraryScript checks one import that finds the declarations of the library,
// for checkLibraryScripts.
func (analyzer *Analyzer) checkLibraryScript(file *shimast.SourceFile, specifier *shimast.Node, found foundModule) {
	other := analyzer.otherScript(file, found)
	if other == "" {
		return
	}

	analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
		"the import of %q can load %s, which does not belong to the library of this plugin, so runForever could do "+
			"anything; install %s from the release of the plugin without a change, and remove the copy, the \"paths\" "+
			"entry, or the entry of \"imports\" or \"exports\" that replaces it",
		specifier.Text(), other, settings.LibraryPackage,
	))
}

// otherScript returns the first thing that an import can load in the place of the
// JavaScript of the library, or "": a path, or a name that has no certain place.
func (analyzer *Analyzer) otherScript(importing *shimast.SourceFile, found foundModule) string {
	files := analyzer.projectFiles

	for _, module := range files.manifests.importedModules(importing, found.specifier) {
		if other := cmp.Or(analyzer.otherScriptOf(module), analyzer.replacedForBrowsers(module)); other != "" {
			return other
		}
	}

	// A bundler that follows "paths" looks beside the declarations.
	return cmp.Or(
		analyzer.otherScriptBeside(string(found.path)),
		analyzer.otherScriptBeside(realPath(files.program, string(found.name))),
	)
}

// otherScriptBeside is otherScript for the folder of the declarations that TypeScript
// reads. A copy in the project needs no package.json.
func (analyzer *Analyzer) otherScriptBeside(declarations string) string {
	folder := path.Dir(declarations)
	manifest := path.Join(folder, settings.PackageFile)

	if fileExists(analyzer.program, manifest) && analyzer.changedManifest(folder) {
		return analyzer.relativePath(manifest)
	}

	return analyzer.changedScript(path.Join(folder, libraryScript))
}

// replacedForBrowsers returns the path of a package.json above the importing file
// whose field "browser" gives another module for this one, or "". Bundlers follow
// it (https://github.com/defunctzombie/package-browser-field-spec), and some look
// further than the nearest package.json.
func (analyzer *Analyzer) replacedForBrowsers(module *importedModule) string {
	for folder, below := module.folder, ""; folder != below; folder, below = path.Dir(folder), folder {
		replaced, isMap := analyzer.projectFiles.manifests.fields(folder)["browser"].(map[string]any)

		if isMap && slices.ContainsFunc(slices.Collect(maps.Keys(replaced)), func(name string) bool {
			return newImportedModule(folder, name).isSameScript(module)
		}) {
			return analyzer.relativePath(path.Join(folder, settings.PackageFile))
		}
	}

	return ""
}

// isSameScript reports whether two names mean the same package or the same path. A
// name can leave out the extension.
func (module *importedModule) isSameScript(other *importedModule) bool {
	return module.packageName == other.packageName &&
		strings.TrimSuffix(module.path, javaScriptExtension) == strings.TrimSuffix(other.path, javaScriptExtension)
}

// otherScriptOf is otherScript for one module that the import can load. The name of
// a file has to be complete, because programs add different extensions. A path
// among the output that no build has written yet cannot be read.
func (analyzer *Analyzer) otherScriptOf(module *importedModule) string {
	files := analyzer.projectFiles

	switch {
	case module.path == "" && hasScheme(module.name) || !module.isPlain():
		return module.name
	case module.path != "":
		if path.Base(module.path) != libraryScript {
			return module.name
		}

		if !fileExists(files.program, module.path) {
			return ""
		}

		return analyzer.changedScript(module.path)
	default:
		return analyzer.otherPackage(module)
	}
}

// otherPackage is otherScriptOf for a package. The nearest folder decides: the
// library has "exports", so neither "import" nor "require" looks further. Without
// any folder nothing runs; only for an entry of "imports" nobody has named the
// package, so there it is no library.
func (analyzer *Analyzer) otherPackage(module *importedModule) string {
	folders := analyzer.projectFiles.manifests.packageFolders(module)

	switch {
	case len(folders) == settings.EmptyLength && module.isEntry:
		return module.name
	case len(folders) == settings.EmptyLength:
		return ""
	case analyzer.changedManifest(folders[settings.FirstElement]):
		return analyzer.relativePath(path.Join(folders[settings.FirstElement], settings.PackageFile))
	default:
		return analyzer.changedScript(path.Join(folders[settings.FirstElement], libraryScript))
	}
}

// changedManifest reports whether the package.json in a folder is missing or says
// something else than the one of the library.
func (analyzer *Analyzer) changedManifest(folder string) bool {
	return manifestDigest(analyzer.projectFiles.manifests.fields(folder)) != settings.LibraryManifestDigest
}

// changedScript returns the path of a file for a message, or "" when it is the
// JavaScript of the library. The file system follows a link, so the text is that of
// the file that runs.
func (analyzer *Analyzer) changedScript(name string) string {
	isLibrary, known := analyzer.libraryScripts[name]
	if !known {
		text, exists := analyzer.program.TSProgram.Host().FS().ReadFile(shimtspath.RootedFilePathFromNormalized(name))
		isLibrary = exists && LibraryDigest(text) == settings.LibraryScriptDigest
		analyzer.libraryScripts[name] = isLibrary
	}

	if isLibrary {
		return ""
	}

	return analyzer.relativePath(name)
}

// checkExportedAgain reports an import of an installed package that exports a
// value of the library, such as runForever. The JavaScript of the package
// decides what this name is, and nobody reads it.
func (analyzer *Analyzer) checkExportedAgain(file *shimast.SourceFile, specifier *shimast.Node, found foundModule) {
	name := analyzer.exportedAgain(found.file)
	if name == "" {
		return
	}

	analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
		"%q exports %s of the library again, and nobody reads the JavaScript that decides what this name is; "+
			"import it from %s, or use import type when only types are needed",
		specifier.Text(), name, settings.LibraryPackage,
	))
}

// exportedAgain returns the first value of the library that a file outside of it
// exports, by its name in the library, or "".
func (analyzer *Analyzer) exportedAgain(file *shimast.SourceFile) string {
	name, known := analyzer.exportedLibrary[file]
	if known {
		return name
	}

	var names []string

	for _, value := range analyzer.exportedValues(file) {
		if value != nil && slices.ContainsFunc(value.Declarations(), func(declaration *shimast.Node) bool {
			return analyzer.isLibraryFile(sourceFileOf(declaration))
		}) {
			names = append(names, nameOfLibraryValue(value))
		}
	}

	if len(names) > settings.EmptyLength {
		name = slices.Min(names)
	}

	analyzer.exportedLibrary[file] = name

	return name
}

// nameOfLibraryValue is the name of a value of the library in a message. The name
// of the symbol of a whole module is its path.
func nameOfLibraryValue(value *shimast.Symbol) string {
	if value.Flags()&shimast.SymbolFlagsValueModule != noFlags {
		return "everything"
	}

	return value.Name()
}

// checkLibraryAdditions reports each "declare module" that adds to the library.
// TypeScript merges it with the declarations of the library, and no JavaScript
// belongs to what it adds.
func (analyzer *Analyzer) checkLibraryAdditions(file *shimast.SourceFile) {
	for _, specifier := range file.ModuleAugmentations {
		if specifier.Kind != shimast.KindStringLiteral || !namesLibrary(specifier.Text()) &&
			!analyzer.isLibraryFile(findModule(analyzer.program, file, specifier).file) {
			continue
		}

		analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
			"declare module %q adds to the library, and nothing proves that its JavaScript does what is declared "+
				"here; remove it",
			specifier.Text(),
		))
	}
}
