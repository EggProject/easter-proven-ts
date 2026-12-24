package analyze

import (
	"path"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// exclusions tells which files belong to a package in "exclude": those in its
// folder in node_modules, and those in the folder that a link in node_modules
// leads to, as npm makes one for the package of a workspace. The name in a
// package.json excludes nothing, because whoever writes the code can put such a
// file beside it.
type exclusions struct {
	program   *driver.Program
	manifests *packageManifests
	// linked has the package of each real folder that a link leads to: "" when
	// it is not excluded, and for the folder of the project itself.
	linked map[string]string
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
		linked:    map[string]string{},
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
	excluded.linked[realPath(program, string(program.TSProgram.CommandLine().BaseDirectory()))] = ""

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
// found none. When two names lead to one folder, an excluded one counts, and of two
// excluded ones the first in the alphabet, so that messages do not change from
// run to run.
func (excluded *exclusions) addLink(found string) {
	link, installed := installedFolder(found)
	if !installed || excluded.links[link] {
		return
	}

	excluded.links[link] = true

	name, _ := installedPackage(found)
	if !excluded.options.Excluded(name) {
		name = ""
	}

	folder := realPath(excluded.program, link)
	if known := excluded.linked[folder]; known == "" || name != "" && name < known {
		excluded.linked[folder] = name
	}
}

// packageOf returns the excluded package that a file belongs to, or "".
func (excluded *exclusions) packageOf(name shimtspath.RootedFilePath) string {
	if len(excluded.options.Exclude) == settings.EmptyLength {
		return ""
	}

	return excluded.packageAt(realPath(excluded.program, string(name)))
}

// packageAt returns the excluded package that a real path belongs to, or "": the
// one that its folder in node_modules names, or else the innermost linked folder
// around it. A package manager can keep a package under another name in
// node_modules, as Yarn does in .store, so a link can name that one too. The
// packages in a folder node_modules do not belong to the package around it.
func (excluded *exclusions) packageAt(name string) string {
	if packageName, installed := installedPackage(name); installed && excluded.options.Excluded(packageName) {
		return packageName
	}

	for folder := path.Dir(name); folder != path.Dir(folder); folder = path.Dir(folder) {
		if packageName, linked := excluded.linked[folder]; linked || path.Base(folder) == settings.NodeModules {
			return packageName
		}
	}

	return ""
}
