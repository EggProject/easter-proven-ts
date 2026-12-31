package analyze

import (
	"path"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Bundlers put a file or a package in the place of another one when a field of a
// package.json says so: "browser", "react-native", or the "alias" of Parcel
// (https://github.com/defunctzombie/package-browser-field-spec,
// https://parceljs.org/features/dependency-resolution/#aliases). Which field a tool
// reads is a setting of the tool, so every field counts that has the form.

// replacement is one key of such a field and what stands in its place.
type replacement struct {
	// folder is the one of the package.json.
	folder string
	field  string
	// replaced is the module that the key names.
	replaced *importedModule
	targets  []string
	// isUnknown says that a tool puts no module there: an empty one for the value false, or
	// a global variable for the "global" of Parcel.
	isUnknown bool
}

const (
	// aliasField is the field of Parcel. Its keys count for every path in a package, and can
	// be patterns (https://parceljs.org/features/dependency-resolution/#package-aliases,
	// https://parceljs.org/features/dependency-resolution/#glob-aliases).
	aliasField = "alias"
	// globalVariable names a global variable in the place of a module
	// (https://parceljs.org/features/dependency-resolution/#global-aliases).
	globalVariable = "global"
	// matchedText is what the first * of a pattern stands for, in a target of Parcel.
	matchedText = "$1"
	// signsOfPatterns start the part of a key that is no plain name.
	signsOfPatterns = "*?[{("
)

// replacementsAbove returns the replacements of each package.json in a folder and above it.
// The nearest one decides for most tools, and the one of the whole project for Parcel.
func (manifests *packageManifests) replacementsAbove(folder string) []replacement {
	found, isKnown := manifests.replacing[folder]
	if isKnown {
		return found
	}

	// The answer rests on this package.json, also when it is not there yet (restsOnResolution).
	manifests.choosing[folder] = true
	found = manifests.replacementsIn(folder)

	if above := path.Dir(folder); above != folder {
		found = append(found, manifests.replacementsAbove(above)...)
	}

	manifests.replacing[folder] = found

	return found
}

// replacementsIn is replacementsAbove for one folder.
func (manifests *packageManifests) replacementsIn(folder string) []replacement {
	var found []replacement

	for field, value := range manifests.fields(folder) {
		replaced, isObject := value.(map[string]any)
		if !isObject || slices.Contains(settings.FieldsWithoutPlaces(), field) {
			continue
		}

		for name, target := range replaced {
			found = append(found, replacement{
				folder: folder, field: field, replaced: newImportedModule(folder, name), targets: textsIn(target),
				isUnknown: holdsNoModule(field, target),
			})
		}
	}

	slices.SortFunc(found, func(one, other replacement) int {
		return strings.Compare(one.field+separator+one.replaced.name, other.field+separator+other.replaced.name)
	})

	return found
}

// holdsNoModule reports whether a tool puts no module in the place of a key with this value.
func holdsNoModule(field string, target any) bool {
	kept, isAnswer := target.(bool)
	if isAnswer {
		return !kept && slices.Contains(fieldsOfBundlers(), field)
	}

	members, isObject := target.(map[string]any)
	_, isGlobal := members[globalVariable]

	return isObject && isGlobal && field == aliasField
}

// textsIn returns every text in a value of a package.json, also behind conditions.
func textsIn(value any) []string {
	switch part := value.(type) {
	case string:
		return []string{part}
	case []any:
		var texts []string
		for _, one := range part {
			texts = append(texts, textsIn(one)...)
		}

		return texts
	case map[string]any:
		var texts []string
		for _, one := range part {
			texts = append(texts, textsIn(one)...)
		}

		slices.Sort(texts)

		return texts
	default:
		return nil
	}
}

// modulesInPlaceOf returns the modules that a package.json above a folder puts in the place of
// a module, and those to which a tsconfig.json leads its name.
func (reader *placeReader) modulesInPlaceOf(folder string, module *importedModule) []*importedModule {
	modules := reader.configuredModules(folder, module)

	for _, one := range reader.files.manifests.replacementsAbove(folder) {
		if reader.namesModule(one.replaced, module) {
			modules = append(modules, one.modulesOfAll(one.targets, module.followed)...)
		} else if targets, isAlias := one.targetsOfAlias(module); isAlias {
			modules = append(modules, one.modulesOfAll(targets, module.followed+one.key())...)
		}
	}

	return modules
}

// modulesOfAll is modulesOf for several targets, with the keys that were followed to them.
func (one replacement) modulesOfAll(targets []string, followed string) []*importedModule {
	modules := make([]*importedModule, settings.EmptyLength, len(targets))
	for _, target := range targets {
		modules = append(modules, one.modulesOf(target)...)
	}

	for _, module := range modules {
		module.followed = followed
	}

	return modules
}

// key is the text that stands for the replacement in importedModule.followed.
func (one replacement) key() string {
	return strings.Join([]string{"", one.folder, one.replaced.name, ""}, "\n")
}

// targetsOfAlias returns what a key of "alias" puts in the place of a module that has not the
// name of the key itself, and reports whether it names the module: the key of a package counts
// for each path in it, and a pattern for each name that it matches. Without targets a pattern
// has a form that is not read here.
func (one replacement) targetsOfAlias(module *importedModule) ([]string, bool) {
	key := one.replaced

	switch {
	case one.field != aliasField || key.path != "" || module.path != "" ||
		strings.Contains(module.followed, one.key()):
		return nil, false
	case strings.ContainsAny(key.name, signsOfPatterns):
		return one.targetsOfPattern(module.name)
	case key.inPackage != "" || key.packageName != module.packageName:
		return nil, false
	default:
	}

	var targets []string
	for _, target := range one.targets {
		targets = append(targets, strings.TrimSuffix(target, separator)+separator+module.inPackage)
	}

	return targets, true
}

// targetsOfPattern is targetsOfAlias for a key that is a pattern.
func (one replacement) targetsOfPattern(name string) ([]string, bool) {
	pattern := one.replaced.name
	if strings.ContainsAny(strings.Replace(pattern, anyText, "", singleElement), signsOfPatterns) {
		return nil, strings.HasPrefix(name, pattern[:strings.IndexAny(pattern, signsOfPatterns)])
	}

	matches := matchPatterns([]string{pattern}, name)
	if len(matches) == settings.EmptyLength {
		return nil, false
	}

	var targets []string
	for _, target := range one.targets {
		targets = append(targets, strings.ReplaceAll(target, matchedText, matches[settings.FirstElement].text))
	}

	return targets, true
}

// configuredModules returns the modules to which "paths" and "baseUrl" lead the name of a
// module. esbuild follows these also for a name that comes from a package.json
// (https://github.com/evanw/esbuild/blob/main/internal/resolver/resolver.go, loadNodeModules).
func (reader *placeReader) configuredModules(folder string, module *importedModule) []*importedModule {
	if module.path != "" {
		return nil
	}

	names := reader.analyzer.placesInPaths(reader.importing, module.name)
	modules := make([]*importedModule, settings.EmptyLength, len(names))

	for _, name := range names {
		configured := newImportedModule(folder, module.name)
		configured.packageName, configured.inPackage, configured.path = "", "", name
		configured.isConfigured = true
		modules = append(modules, configured)
	}

	return modules
}

// placesWithoutModule returns each package.json above a folder that puts no module in the place
// of a module: an empty one, so that every name of it is undefined, a global variable, or
// what a pattern gives that is not read.
func (reader *placeReader) placesWithoutModule(folder string, module *importedModule) []importedPlace {
	var places []importedPlace

	for _, one := range reader.files.manifests.replacementsAbove(folder) {
		targets, isAlias := one.targetsOfAlias(module)
		isUnread := one.isUnknown || len(targets) == settings.EmptyLength

		if one.isUnknown && reader.namesModule(one.replaced, module) || isAlias && isUnread {
			places = append(places, unknownAt(path.Join(one.folder, settings.PackageFile), true))
		}
	}

	return places
}

// namesModule reports whether the key of a replacement can mean a module: the same path or
// package, with or without an extension, or a file of the installed package.
func (reader *placeReader) namesModule(key, module *importedModule) bool {
	switch {
	case key.name == module.name:
		return true
	case module.path != "":
		return key.path != "" && (reader.isSameName(key.path, module.path) ||
			reader.isSameName(key.path, path.Join(module.path, indexName)))
	case key.path != "":
		return slices.ContainsFunc(reader.files.manifests.packageFolders(module), func(folder string) bool {
			return isInFolder(key.path, folder) || isInFolder(key.path, realPath(reader.files.program, folder))
		})
	default:
		return key.packageName == module.packageName && reader.isSameName(
			path.Join(currentFolder, key.inPackage), path.Join(currentFolder, module.inPackage),
		)
	}
}

// isSameName reports whether two paths can name one file, one of them without its extension.
func (reader *placeReader) isSameName(one, other string) bool {
	return isNamedAs(one, other, reader.endings) || isNamedAs(other, one, reader.endings)
}

// modulesOf returns the modules that a target can name. One that starts with a . is a path;
// tools read another one as a package or as a path from the folder of the package.json, for
// which Parcel also writes ~. A text such as a version, in a field that no bundler reads by
// itself, names neither.
func (one replacement) modulesOf(target string) []*importedModule {
	isRead := slices.Contains(fieldsOfBundlers(), one.field)
	if !isRelative(target) && !isRead && (hasScheme(target) || !isPlainPath(target)) {
		return nil
	}

	inProject := newImportedModule(one.folder, target)
	inProject.packageName, inProject.inPackage = "", ""
	inProject.path = path.Join(one.folder, strings.TrimPrefix(target, "~"))
	inProject.isEntry = isRelative(target) || hasScheme(target)

	if inProject.isEntry {
		return []*importedModule{inProject}
	}

	modules := []*importedModule{inProject}
	if named := newImportedModule(one.folder, target); named.path == "" {
		modules = append(modules, named)
	}

	return modules
}
