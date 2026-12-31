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

const (
	// patternCharacters make a name in a package.json a pattern for Parcel.
	patternCharacters = "*?[]{}!"
)

// extensionsOfScripts are the extensions that a tool tries for a script.
func extensionsOfScripts() []string { return append(extensionsOfTools(), javaScriptExtension) }

// replacingFields are the fields of a package.json that can give another module for one:
// "browser" (https://github.com/defunctzombie/package-browser-field-spec), for Metro each
// field that can name the start of a package
// (https://github.com/facebook/metro/blob/main/docs/Resolution.md), and "alias" for Parcel
// (https://parceljs.org/features/dependency-resolution/).
func replacingFields() []string {
	return []string{"browser", "react-native", "main", "alias"}
}

// scriptDigests are the digests of the two files with the JavaScript of the library
// by their names: "require" loads index.js, and "import" index.mjs.
func scriptDigests() map[string]string {
	return map[string]string{
		indexName + javaScriptExtension: settings.LibraryScriptDigest,
		indexName + moduleExtension:     settings.LibraryModuleDigest,
	}
}

// LibraryManifestDigest is the digest of what a package.json says, without the
// version, or "" for a text that is no JSON object. Everything else counts: a
// bundler can follow fields that Node.js does not know, such as "browser".
func LibraryManifestDigest(text string) string {
	var fields map[string]any
	if json.Unmarshal([]byte(text), &fields) != nil {
		return ""
	}

	delete(fields, "version")

	// The keys of a map are written in their order, so the order in the file does not count.
	known, encodeError := json.Marshal(fields)
	if encodeError != nil {
		return ""
	}

	return LibraryDigest(string(known))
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
		case found.file == nil || !analyzer.projectFiles.has(found.file) && !analyzer.isExcludedFile(found.file):
			analyzer.checkExportedAgain(file, specifier)
		default:
		}
	}
}

// checkLibraryScript checks one import that finds the declarations of the library,
// for checkLibraryScripts.
func (analyzer *Analyzer) checkLibraryScript(file *shimast.SourceFile, specifier *shimast.Node, found foundModule) {
	other := analyzer.otherScript(file, found)
	if other == "" {
		// Something else can still run in place of the package, as for every installed one.
		if unread := analyzer.unreadJavaScript(file, found); unread != "" {
			analyzer.report(file, specifier, diagnostic.Configuration, unread)
		}

		return
	}

	analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
		"the import of %q can load %s, which does not belong to the library of this plugin, so %s could do "+
			"anything; install %s from the release of the plugin without a change, and remove the copy, the \"paths\" "+
			"entry, or the entry of the package.json that replaces it",
		specifier.Text(), other, settings.RunForever, settings.LibraryPackage,
	))
}

// otherScript returns the first thing that an import can load in the place of the
// JavaScript of the library, or "": a path, or a name that has no certain place.
func (analyzer *Analyzer) otherScript(importing *shimast.SourceFile, found foundModule) string {
	files, endings := analyzer.projectFiles, analyzer.endingsOf(importing)

	for _, module := range files.manifests.importedModules(importing, found.specifier) {
		if other := cmp.Or(analyzer.otherScriptOf(module), analyzer.replacedByManifest(module)); other != "" {
			return other
		}
	}

	beside := cmp.Or(
		analyzer.otherScriptBeside(string(found.path), endings),
		analyzer.otherScriptBeside(realPath(files.program, string(found.name)), endings),
	)
	if beside != "" {
		return beside
	}

	// A bundler that follows "paths" can pass over the target that TypeScript takes.
	for _, target := range analyzer.placesInPaths(importing, found.specifier) {
		if other := analyzer.otherScriptAt(target, endings); other != "" {
			return other
		}
	}

	return ""
}

// otherScriptBeside is otherScript for the folder of the declarations that TypeScript
// reads, where a bundler that follows "paths" looks. A copy in the project needs no
// package.json.
func (analyzer *Analyzer) otherScriptBeside(declarations string, endings []string) string {
	folder := path.Dir(declarations)
	script := path.Join(folder, indexName+javaScriptExtension)

	if strings.HasSuffix(declarations, moduleDeclarations) {
		script = path.Join(folder, indexName+moduleExtension)
	}

	return cmp.Or(
		analyzer.otherManifest(folder), analyzer.changedScript(script), analyzer.otherScriptAt(script, endings),
	)
}

// otherScriptAt is otherScript for a path that a bundler can follow: a script, its
// declarations, a name without its extension, or a folder. Programs add different
// extensions, so each file with the name counts that a program can run, and each script
// that a build can still write.
func (analyzer *Analyzer) otherScriptAt(target string, endings []string) string {
	name := shimtspath.RemoveFileExtension(target)

	if folderExists(analyzer.program, target) {
		if other := analyzer.otherManifest(target); other != "" {
			return other
		}

		name = path.Join(target, indexName)
	}

	scripts := slices.DeleteFunc(analyzer.projectFiles.manifests.filesNamed(name, endings), neverRuns)
	for _, extension := range extensionsOfScripts() {
		scripts = append(scripts, name+extension)
	}

	for _, script := range scripts {
		if other := analyzer.replacedScript(script); other != "" {
			return other
		}
	}

	return analyzer.replacedByManifest(newImportedModule(path.Dir(name), name))
}

// otherManifest returns the path of the package.json in a folder when it is not the
// one of the library, or "".
func (analyzer *Analyzer) otherManifest(folder string) string {
	manifest := path.Join(folder, settings.PackageFile)
	if !fileExists(analyzer.program, manifest) || !analyzer.changedManifest(folder) {
		return ""
	}

	return analyzer.relativePath(manifest)
}

// replacedByManifest returns the path of a package.json above the importing file, or
// above the file that it imports, that gives another module for this one, or "". Some
// bundlers look further than the nearest package.json.
func (analyzer *Analyzer) replacedByManifest(module *importedModule) string {
	for folder := range foldersAbove(module.folder) {
		fields := analyzer.projectFiles.manifests.fields(folder)

		if slices.ContainsFunc(replacingFields(), func(field string) bool {
			replaced, isMap := fields[field].(map[string]any)

			return isMap && slices.ContainsFunc(slices.Collect(maps.Keys(replaced)), func(name string) bool {
				return module.isNamedBy(folder, name)
			})
		}) {
			return analyzer.relativePath(path.Join(folder, settings.PackageFile))
		}
	}

	return ""
}

// isNamedBy reports whether a name in the package.json of a folder means this package or
// this path. A name can leave out the extension.
func (module *importedModule) isNamedBy(folder, name string) bool {
	if strings.ContainsAny(name, patternCharacters) {
		return module.isInPattern(folder, name)
	}

	other := newImportedModule(folder, name)

	return module.packageName == other.packageName &&
		shimtspath.RemoveFileExtension(module.path) == shimtspath.RemoveFileExtension(other.path)
}

// isInPattern reports whether a pattern can mean this package or this path. Only the text
// before its first special character and after its last one is compared, so a pattern can
// count that does not match, and none that matches is missed.
func (module *importedModule) isInPattern(folder, pattern string) bool {
	name := module.packageName
	if module.path != "" {
		inFolder := strings.TrimPrefix(module.path, strings.TrimSuffix(folder, separator)+separator)
		name = currentFolder + separator + inFolder
	}

	first := strings.IndexAny(pattern, patternCharacters)
	last := strings.LastIndexAny(pattern, patternCharacters)
	end := strings.TrimLeft(pattern[last:], patternCharacters)

	return strings.HasPrefix(name, pattern[:first]) &&
		slices.ContainsFunc(append(extensionsOfScripts(), ""), func(extension string) bool {
			return strings.HasSuffix(name+extension, end)
		})
}

// otherScriptOf is otherScript for one module that the import can load. The name of
// a file has to be complete, because programs add different extensions.
func (analyzer *Analyzer) otherScriptOf(module *importedModule) string {
	switch {
	case module.path == "" && hasScheme(module.name) || !module.isPlain():
		return module.name
	case module.path == "":
		return analyzer.otherPackage(module)
	case scriptDigests()[path.Base(module.path)] == "":
		return module.name
	default:
		return analyzer.replacedScript(module.path)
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
		folder := folders[settings.FirstElement]

		return cmp.Or(
			analyzer.changedScript(path.Join(folder, indexName+javaScriptExtension)),
			analyzer.changedScript(path.Join(folder, indexName+moduleExtension)),
		)
	}
}

// changedManifest reports whether the package.json in a folder is missing or says
// something else than the one of the library.
func (analyzer *Analyzer) changedManifest(folder string) bool {
	return LibraryManifestDigest(analyzer.projectFiles.manifests.text(folder)) != settings.LibraryManifestDigest
}

// replacedScript is changedScript for a path that can be empty: then "" too, unless
// TypeScript writes a source of the project there. What another program writes later
// cannot be read.
func (analyzer *Analyzer) replacedScript(name string) string {
	if !fileExists(analyzer.program, name) && !analyzer.writesScript(name) {
		return ""
	}

	return analyzer.changedScript(name)
}

// writesScript reports whether a script is a source of the project, or the JavaScript
// that TypeScript writes for one, so that a build puts it in the place of another.
func (analyzer *Analyzer) writesScript(name string) bool {
	return analyzer.projectFiles.isAnalysed(realPlace(analyzer.program, name))
}

// changedScript returns the path of a file for a message, or "" when it is the
// JavaScript of the library. The file system follows a link, so the text is that of
// the file that runs.
func (analyzer *Analyzer) changedScript(name string) string {
	isLibrary, known := analyzer.libraryScripts[name]
	if !known {
		text, exists := analyzer.program.FS.ReadFile(shimtspath.RootedFilePathFromNormalized(name))
		isLibrary = exists && LibraryDigest(text) == scriptDigests()[path.Base(name)] && !analyzer.writesScript(name)
		analyzer.libraryScripts[name] = isLibrary
	}

	if isLibrary {
		return ""
	}

	return analyzer.relativePath(name)
}

// checkExportedAgain reports each name of an import that stands for a value of the
// library, such as runForever, while the import finds an installed package or a
// "declare module". Nobody reads the JavaScript that decides what the name is. An
// import of a whole module names no value, and neither does one of another name.
func (analyzer *Analyzer) checkExportedAgain(file *shimast.SourceFile, specifier *shimast.Node) {
	for _, name := range namesOfImport(specifier.Parent) {
		value := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(name))
		if value == nil || !analyzer.isValue(value) ||
			!slices.ContainsFunc(value.Declarations(), func(declaration *shimast.Node) bool {
				return analyzer.isLibraryFile(sourceFileOf(declaration))
			}) {
			continue
		}

		analyzer.report(file, name, diagnostic.Configuration, fmt.Sprintf(
			"%q exports %s of the library again, and nobody reads the JavaScript that decides what this name is; "+
				"import it from %s, or use import type when only types are needed",
			specifier.Text(), nameOfLibraryValue(value), settings.LibraryPackage,
		))
	}
}

// namesOfImport returns the names that an import or export takes out of a module:
// those in braces and that of its default export.
func namesOfImport(statement *shimast.Node) []*shimast.Node {
	var names []*shimast.Node

	statement.ForEachChild(func(child *shimast.Node) bool {
		switch child.Kind {
		case shimast.KindImportClause, shimast.KindNamedImports, shimast.KindNamedExports:
			names = append(names, namesOfImport(child)...)
		case shimast.KindImportSpecifier, shimast.KindExportSpecifier:
			names = append(names, child.Name())
		case shimast.KindIdentifier:
			names = append(names, child)
		default:
		}

		return false
	})

	return names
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
