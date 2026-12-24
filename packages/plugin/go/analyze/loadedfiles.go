package analyze

import (
	"cmp"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript says which file it reads for an import, but not which one the
// import names: src/shop.data.d.ts can stand for shop.data and for shop.data.js.
// This file finds what runs, by the rules of Node.js
// (https://nodejs.org/api/modules.html#all-together).

const (
	// anyText is the part of a key in "exports", "imports" and "paths" that
	// stands for any text.
	anyText = "*"
	// wholePackage is the key of a package itself in "exports".
	wholePackage = "."
	// entryMark starts a specifier that "imports" of a package.json explains.
	entryMark = "#"
	// typesCondition is the condition that only TypeScript follows. It can have a
	// range of versions after it, as in types@>=5.
	typesCondition = "types"
	// separator stands between the parts of a path.
	separator = "/"
	// indexName is the file of a folder, without its extension.
	indexName           = "index"
	javaScriptExtension = ".js"
	// notInNames are the characters with which a runner or a bundler can load
	// another file than the one a specifier names: Node.js decodes %2e and cuts off
	// what follows a ? or a #, and webpack runs a loader before a !.
	notInNames = "%?#!\\"
)

// searchFolders returns the folders from which a file looks for what it
// imports: its own by its name, which counts with --preserve-symlinks, its own by
// the real path, and the one that TypeScript writes its JavaScript to.
func searchFolders(program *driver.Program, importing *shimast.SourceFile) []string {
	name := string(importing.FileName())
	folders := []string{path.Dir(name), path.Dir(realPath(program, name))}

	if written := outputPath(program, importing, path.Dir(name)); written != "" {
		folders = append(folders, written, realFolder(program, written))
	}

	slices.Sort(folders)

	return slices.Compact(folders)
}

// outputPath returns the place that "outDir" gives a path among the sources, or
// "", when TypeScript writes no JavaScript for the importing file to another
// folder. A project under "references" has its own "outDir".
func outputPath(program *driver.Program, importing *shimast.SourceFile, name string) string {
	if importing.IsDeclarationFile || program.TSProgram.IsSourceFileFromExternalLibrary(importing) {
		return ""
	}

	options, common := program.TSProgram.Options(), program.TSProgram.CommonSourceDirectory
	if referenced := program.TSProgram.GetRedirectForResolution(importing); referenced != nil {
		options, common = referenced.CompilerOptions(), referenced.CommonSourceDirectory
	}

	if options.OutDir == "" {
		return ""
	}

	below, isBelow := strings.CutPrefix(name+separator, strings.TrimSuffix(string(common()), separator)+separator)
	if !isBelow {
		return ""
	}

	return path.Join(string(options.OutDir), below)
}

// realFolder returns the path of a folder without links, also when no build has
// made the last folders of it yet.
func realFolder(program *driver.Program, folder string) string {
	existing, missing := folder, ""

	for !folderExists(program, existing) && existing != path.Dir(existing) {
		existing, missing = path.Dir(existing), path.Join(path.Base(existing), missing)
	}

	return path.Join(realPath(program, existing), missing)
}

func folderExists(program *driver.Program, name string) bool {
	return program.TSProgram.Host().FS().DirectoryExists(shimtspath.RootedDirectoryPath(name))
}

func fileExists(program *driver.Program, name string) bool {
	return program.TSProgram.Host().FS().FileExists(shimtspath.RootedFilePathFromNormalized(name))
}

// loadedFile returns the file that "require" loads for a path, or "":
// LOAD_AS_FILE and LOAD_AS_DIRECTORY of Node.js.
func loadedFile(program *driver.Program, name string) string {
	places := append([]string{name}, withExtensions(name)...)

	if folderExists(program, name) {
		if entry, isText := packageFields(program, name)["main"].(string); isText && entry != "" {
			entry = path.Join(name, entry)
			places = append(places, entry)
			places = append(places, withExtensions(entry)...)
			places = append(places, withExtensions(path.Join(entry, indexName))...)
		}

		places = append(places, withExtensions(path.Join(name, indexName))...)
	}

	found := slices.IndexFunc(places, func(place string) bool { return fileExists(program, place) })
	if found == notFound {
		return ""
	}

	return places[found]
}

// withExtensions returns a path with each extension that "require" adds.
func withExtensions(name string) []string {
	return []string{name + javaScriptExtension, name + ".json", name + ".node"}
}

// packageFields returns what the package.json in a folder holds, or nothing when
// there is none that can be read.
func packageFields(program *driver.Program, folder string) map[string]any {
	name := shimtspath.RootedFilePathFromNormalized(path.Join(folder, settings.PackageFile))

	text, exists := program.TSProgram.Host().FS().ReadFile(name)
	if !exists {
		return nil
	}

	var fields map[string]any
	if json.Unmarshal([]byte(text), &fields) != nil {
		return nil
	}

	return fields
}

// hasExports reports whether Node.js follows the field "exports" of a
// package.json. It passes over a value of another kind, such as false.
func hasExports(fields map[string]any) bool {
	switch fields["exports"].(type) {
	case string, []any, map[string]any:
		return true
	default:
		return false
	}
}

// importedModule is one module that an import can load.
type importedModule struct {
	// folder is where the search for a package starts.
	folder string
	// path is the module when the import names it by its path, or "".
	path string
	// packageName and inPackage are the package and the path in it: @market/shop
	// and lib/price for @market/shop/lib/price.
	packageName string
	inPackage   string
}

// newImportedModule returns the module that a specifier means in a folder.
func newImportedModule(folder, specifier string) importedModule {
	module := importedModule{folder: folder, path: "", packageName: "", inPackage: ""}

	switch {
	case strings.HasPrefix(specifier, "."):
		module.path = path.Join(folder, specifier)
	case namesPath(specifier):
		module.path = path.Clean(specifier)
	case strings.HasPrefix(specifier, "@"):
		scope, scoped, _ := strings.Cut(specifier, separator)
		name, inPackage, _ := strings.Cut(scoped, separator)
		module.packageName, module.inPackage = scope+separator+name, inPackage
	default:
		module.packageName, module.inPackage, _ = strings.Cut(specifier, separator)
	}

	return module
}

// importedModules returns the modules that a specifier in a file can stand for.
// Only a name such as #shop stands for something else than itself: for its entry
// in "imports" of the nearest package.json.
func importedModules(program *driver.Program, importing *shimast.SourceFile, specifier string) []importedModule {
	var modules []importedModule

	for _, folder := range searchFolders(program, importing) {
		if !strings.HasPrefix(specifier, entryMark) {
			modules = append(modules, newImportedModule(folder, specifier))

			continue
		}

		around := nearestManifest(program, folder)
		for _, target := range targetsOf(packageFields(program, around)["imports"], specifier) {
			modules = append(modules, newImportedModule(around, target))
		}
	}

	return modules
}

// nearestManifest returns the nearest folder with a package.json, or the folder
// itself when there is none. TypeScript remembers where it has found one.
func nearestManifest(program *driver.Program, folder string) string {
	around := program.TSProgram.GetNearestAncestorDirectoryWithPackageJson(shimtspath.RootedDirectoryPath(folder))

	return cmp.Or(string(around), folder)
}

// targetsOf returns the files and packages that "exports" or "imports" of a
// package.json gives for a name, under every condition but those of types,
// because the options of whoever runs the program choose the conditions.
func targetsOf(entries any, name string) []string {
	mapped, isMap := entries.(map[string]any)
	if !isMap || !slices.ContainsFunc(slices.Collect(maps.Keys(mapped)), isEntryName) {
		mapped = map[string]any{wholePackage: entries}
	}

	match := matchKeys(slices.Collect(maps.Keys(mapped)), name)
	targets := targetsIn(mapped[match.key])

	for index, target := range targets {
		targets[index] = strings.ReplaceAll(target, anyText, match.text)
	}

	slices.Sort(targets)

	return slices.Compact(targets)
}

// entryOf returns the key of a path in a package in "exports": "./lib/price" for
// lib/price, and "." for the package itself.
func entryOf(inPackage string) string {
	if inPackage == "" {
		return wholePackage
	}

	return wholePackage + separator + inPackage
}

// isEntryName reports whether a key of "exports" or "imports" is the name of an
// entry and not a condition.
func isEntryName(key string) bool {
	return strings.HasPrefix(key, wholePackage) || strings.HasPrefix(key, entryMark)
}

// targetsIn returns every target in the value of an entry. The value null, which
// refuses the name, has none.
func targetsIn(value any) []string {
	var parts []any

	switch entry := value.(type) {
	case string:
		return []string{entry}
	case []any:
		parts = entry
	case map[string]any:
		maps.DeleteFunc(entry, func(condition string, _ any) bool {
			name, _, _ := strings.Cut(condition, "@")

			return name == typesCondition
		})

		parts = slices.Collect(maps.Values(entry))
	default:
	}

	var targets []string
	for _, part := range parts {
		targets = append(targets, targetsIn(part)...)
	}

	return targets
}

// keyMatch is a key that matches a name, and the text that * stands for in it.
type keyMatch struct {
	key  string
	text string
}

// matchKeys returns the key that a name matches: the name itself, or else the key
// with the longest text before the *, and of two such keys the longer one.
func matchKeys(keys []string, name string) keyMatch {
	best := keyMatch{key: "", text: ""}
	if slices.Contains(keys, name) {
		best.key = name

		return best
	}

	longest := notFound

	for _, key := range keys {
		before, after, isPattern := strings.Cut(key, anyText)

		text, starts := strings.CutPrefix(name, before)
		text, ends := strings.CutSuffix(text, after)

		if isPattern && starts && ends &&
			cmp.Or(cmp.Compare(len(before), longest), cmp.Compare(len(key), len(best.key))) > settings.EmptyLength {
			best, longest = keyMatch{key: key, text: text}, len(before)
		}
	}

	return best
}
