package analyze

import (
	"cmp"
	"path"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// typesScope starts the name of a package that has only the types of another.
	typesScope = "@types/"
	// scopeMark stands in such a name for the / after a scope.
	scopeMark = "__"
)

// exclusions tells which files belong to a package in "exclude": those in its
// folder in node_modules, and those in the folder that a link in node_modules
// leads to, as npm makes one for the package of a workspace. The name in a
// package.json excludes nothing, because whoever writes the code can put such a
// file beside it.
type exclusions struct {
	program   *driver.Program
	manifests *packageManifests
	// linked has the names of the packages whose links lead to a real folder, none
	// for the folder of the project itself.
	linked map[string][]string
	// links are the links that linked has already.
	links   map[string]bool
	options configuration.Options
}

func newExclusions(
	program *driver.Program,
	manifests *packageManifests,
	options configuration.Options,
) *exclusions {
	excluded := &exclusions{
		program:   program,
		manifests: manifests,
		options:   options,
		linked:    map[string][]string{},
		links:     map[string]bool{},
	}

	if len(options.Exclude) == settings.EmptyLength {
		return excluded
	}

	for importing, resolutions := range program.TSProgram.GetResolvedModules() {
		for key, resolved := range resolutions {
			found := foundPath(resolved.OriginalPath, resolved.ResolvedFileName)
			excluded.addLink(string(found))
			excluded.addLoaded(program.TSProgram.GetSourceFileByPath(importing), key.Name)
		}
	}

	for _, resolutions := range program.TSProgram.GetResolvedTypeReferenceDirectives() {
		for _, resolved := range resolutions {
			excluded.addLink(string(foundPath(resolved.OriginalPath, resolved.ResolvedFileName)))
		}
	}

	// A project can depend on itself, or on a folder around it.
	excluded.linked[realPath(program, string(program.TSProgram.CommandLine().BaseDirectory()))] = nil

	return excluded
}

// addLoaded adds the folders that Node.js can load for an excluded package, which
// TypeScript does not find when it takes the types from another package.
func (excluded *exclusions) addLoaded(importing *shimast.SourceFile, specifier string) {
	if importing == nil {
		return
	}

	for _, module := range excluded.manifests.importedModules(importing, specifier) {
		if !excluded.options.Excluded(module.packageName) {
			continue
		}

		for _, folder := range excluded.manifests.packageFolders(module) {
			excluded.addLink(folder)
		}
	}
}

// addLink adds the folder that a link in node_modules leads to. The path is one
// in the package before the link is followed (foundPath), or "" when TypeScript
// found none.
func (excluded *exclusions) addLink(found string) {
	link, installed := installedFolder(found)
	if !installed || excluded.links[link] {
		return
	}

	excluded.links[link] = true

	name, _ := installedPackage(found)
	folder := realPath(excluded.program, link)
	excluded.linked[folder] = append(excluded.linked[folder], name)
}

// packageOf returns the excluded package that a file belongs to, or "".
func (excluded *exclusions) packageOf(name shimtspath.RootedFilePath) string {
	if len(excluded.options.Exclude) == settings.EmptyLength {
		return ""
	}

	return excluded.packageAt(realPath(excluded.program, string(name)))
}

// packageAt is packageOf for a real path.
func (excluded *exclusions) packageAt(name string) string {
	return firstName(excluded.namesAt(name), excluded.excludedName)
}

// describedBy returns the excluded package whose functions a file declares, or "":
// the one that it belongs to, or the one for which a package of @types has the
// types. That package itself is not excluded, so its files are checked.
func (excluded *exclusions) describedBy(name shimtspath.RootedFilePath) string {
	if len(excluded.options.Exclude) == settings.EmptyLength {
		return ""
	}

	names := excluded.namesAt(realPath(excluded.program, string(name)))

	return cmp.Or(firstName(names, excluded.excludedName), firstName(names, func(typesPackage string) string {
		return excluded.excludedName(withTypesIn(typesPackage))
	}))
}

// excludedName returns the name of a package when it is excluded, or "".
func (excluded *exclusions) excludedName(packageName string) string {
	if excluded.options.Excluded(packageName) {
		return packageName
	}

	return ""
}

// namesAt returns the names of the package that a real path belongs to: the one of
// its folder in node_modules, and those of the links to the innermost folder around
// it. A package manager can keep a package under another name in node_modules, as
// Yarn does in .store, so a link can name that one too. The packages in a folder
// node_modules do not belong to the package around it.
func (excluded *exclusions) namesAt(name string) []string {
	var names []string
	if packageName, installed := installedPackage(name); installed {
		names = append(names, packageName)
	}

	for folder := path.Dir(name); folder != path.Dir(folder); folder = path.Dir(folder) {
		if linked, isLinked := excluded.linked[folder]; isLinked || path.Base(folder) == settings.NodeModules {
			return append(names, linked...)
		}
	}

	return names
}

// firstName returns the first name in the alphabet that a function returns for
// these names, or "", so that messages do not change from run to run.
func firstName(names []string, nameOf func(name string) string) string {
	first := ""

	for _, name := range names {
		if found := nameOf(name); first == "" || found != "" && found < first {
			first = found
		}
	}

	return first
}

// withTypesIn returns the package whose types a package of @types has: shop for
// @types/shop and @market/shop for @types/market__shop, or "" for another package
// (https://github.com/DefinitelyTyped/DefinitelyTyped#what-about-scoped-packages).
func withTypesIn(typesPackage string) string {
	name, hasTypes := strings.CutPrefix(typesPackage, typesScope)
	if !hasTypes {
		return ""
	}

	if scope, inScope, isScoped := strings.Cut(name, scopeMark); isScoped {
		return "@" + scope + separator + inScope
	}

	return name
}
