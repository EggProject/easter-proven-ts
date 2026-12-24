package analyze

import (
	"path"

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
	program *driver.Program
	// linked has the package of each real folder that a link leads to: "" when
	// it is not excluded, and for the folder of the project itself.
	linked map[string]string
	// links are the links that linked has already.
	links map[string]bool
	// byDirectory remembers the excluded package of each directory outside
	// node_modules.
	byDirectory map[shimtspath.RootedDirectoryPath]string
	options     configuration.Options
}

func newExclusions(program *driver.Program, options configuration.Options) *exclusions {
	excluded := &exclusions{
		program:     program,
		options:     options,
		linked:      map[string]string{},
		links:       map[string]bool{},
		byDirectory: map[shimtspath.RootedDirectoryPath]string{},
	}

	if len(options.Exclude) == settings.EmptyLength {
		return excluded
	}

	for _, resolutions := range program.TSProgram.GetResolvedModules() {
		for _, resolved := range resolutions {
			excluded.addLink(string(resolved.OriginalPath))
		}
	}

	for _, resolutions := range program.TSProgram.GetResolvedTypeReferenceDirectives() {
		for _, resolved := range resolutions {
			excluded.addLink(string(resolved.OriginalPath))
		}
	}

	// A project can depend on itself, or on a folder around it.
	excluded.linked[excluded.realPath(program.TSProgram.CommandLine().BaseDirectory().AsPath())] = ""

	return excluded
}

// addLink adds the folder that a link in node_modules leads to. The path is the
// one that TypeScript found before it followed the link, or "" when it found
// none. When two names lead to one folder, an excluded one counts, and of two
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

	folder := excluded.realPath(shimtspath.RootedPath(link))
	if known := excluded.linked[folder]; known == "" || name != "" && name < known {
		excluded.linked[folder] = name
	}
}

func (excluded *exclusions) realPath(name shimtspath.RootedPath) string {
	return excluded.program.TSProgram.Host().FS().Realpath(name).AsString()
}

// packageOf returns the excluded package that a file belongs to, or "".
func (excluded *exclusions) packageOf(name shimtspath.RootedFilePath) string {
	if len(excluded.options.Exclude) == settings.EmptyLength {
		return ""
	}

	if packageName, installed := installedPackage(string(name)); installed {
		if excluded.options.Excluded(packageName) {
			return packageName
		}

		return ""
	}

	directory := name.Directory()
	if _, found := excluded.byDirectory[directory]; !found {
		excluded.byDirectory[directory] = excluded.linkedPackage(excluded.realPath(directory.AsPath()))
	}

	return excluded.byDirectory[directory]
}

// linkedPackage returns the excluded package of a real folder outside
// node_modules: the innermost linked folder around it decides.
func (excluded *exclusions) linkedPackage(folder string) string {
	for parent := path.Dir(folder); folder != parent; folder, parent = parent, path.Dir(parent) {
		if name, linked := excluded.linked[folder]; linked {
			return name
		}
	}

	return ""
}
