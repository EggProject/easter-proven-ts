package analyze

import (
	"cmp"
	"net/url"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript looks for types first, in every folder node_modules above a file,
// and for a package without any it takes those of another one: of @types, or of
// a package with the same name further up. Node.js looks for the package itself:
// "import" stops at the nearest folder node_modules/<name>, and "require" goes on
// to the next one when that folder does not hold the file
// (https://nodejs.org/api/esm.html, PACKAGE_RESOLVE, and
// https://nodejs.org/api/modules.html, LOAD_NODE_MODULES). This file finds the
// folders that one of the two can run.

// unreadCode returns the real folder of a package of the project, or the real path
// of a file of it, that an import can run while TypeScript reads a file of another
// package in its place, or "". Nobody reads the JavaScript in it.
func (files *projectFiles) unreadCode(importing *shimast.SourceFile, found foundModule) string {
	read, inPackage := installedFolder(string(found.path))
	if !inPackage || namesPath(found.specifier) {
		return ""
	}

	for _, module := range files.manifests.importedModules(importing, found.specifier) {
		own := cmp.Or(files.ownPackage(module, realPath(files.program, read)), files.unreadFile(importing, module))
		if own != "" {
			return own
		}
	}

	return ""
}

// unreadFile returns the real path of a file of the project that an import can load
// by its path, or "" when the plugin analyses the file or the source from which
// TypeScript writes it.
func (files *projectFiles) unreadFile(importing *shimast.SourceFile, module importedModule) string {
	for _, name := range files.manifests.pathsOutOfPackages(module) {
		loaded := files.manifests.loadedFile(name)
		if loaded == "" {
			continue
		}

		found := realPath(files.program, loaded)
		if files.isOwnFolder(path.Dir(found)) && !files.isAnalysed(importing, loaded) {
			return found
		}
	}

	return ""
}

// isAnalysed reports whether a file is a source of the project, or the JavaScript
// that TypeScript writes from one.
func (files *projectFiles) isAnalysed(importing *shimast.SourceFile, name string) bool {
	program := files.program.TSProgram
	source := cmp.Or(outputFoldersOf(files.program, importing).sourcePath(name), name)
	mode := program.GetDefaultResolutionModeForFile(importing)
	resolved := shimcompiler.ResolveModuleName(program, source, importing.FileName(), mode)

	return resolved.IsResolved() && files.sources[program.GetSourceFileForResolvedModule(resolved)]
}

// ownPackage returns the real folder of the first package of the project that an
// import can run, other than the one that TypeScript reads, or "". A nearer
// folder hides it only when it holds what the import names.
func (files *projectFiles) ownPackage(module importedModule, read string) string {
	folders := files.manifests.packageFolders(module)

	first := slices.IndexFunc(folders, func(folder string) bool {
		found := realPath(files.program, folder)

		return found != read && files.isOwnFolder(found)
	})
	if first == notFound || slices.ContainsFunc(folders[:first], func(nearer string) bool {
		return files.manifests.holds(nearer, module.inPackage)
	}) {
		return ""
	}

	return realPath(files.program, folders[first])
}

// holds reports whether it is shown that a folder of a package has the file that
// an import names, so that the search ends there. With "exports" in its
// package.json a target has to name the file, under one condition at least, and
// without a character that a runner can read in another way.
func (manifests *packageManifests) holds(folder, inPackage string) bool {
	fields := manifests.fields(folder)
	if !hasExports(fields) {
		return manifests.loadedFile(path.Join(folder, inPackage)) != ""
	}

	return slices.ContainsFunc(targetsOf(fields["exports"], entryOf(inPackage)), func(target string) bool {
		return !strings.ContainsAny(target, notInNames) && fileExists(manifests.program, path.Join(folder, target))
	})
}

// isOwnFolder reports whether a real folder belongs to the project: it is under
// no folder named node_modules and not of an excluded package.
func (files *projectFiles) isOwnFolder(folder string) bool {
	inside := folder + separator
	_, installed := installedPackage(inside)

	return !installed && files.exclusions.packageAt(inside) == ""
}

// packageFolders returns the folders in which a runner looks for the package of a
// module, the nearest first: node_modules/<name> in each folder above, or only
// the package around it when that has this name itself and "exports".
func (manifests *packageManifests) packageFolders(module importedModule) []string {
	program := manifests.program

	if module.packageName == "" {
		return nil
	}

	if around := nearestManifest(program, module.folder); nameOfPackage(program, around) == module.packageName &&
		hasExports(manifests.fields(around)) {
		return []string{around}
	}

	var found []string

	for folder, below := module.folder, ""; folder != below; folder, below = path.Dir(folder), folder {
		if one := path.Join(folder, settings.NodeModules, module.packageName); folderExists(program, one) {
			found = append(found, one)
		}
	}

	return found
}

// pathsOutOfPackages returns the paths of a module that are in no package: that of
// an entry of "imports" that names a file, and one that leads out of its package,
// such as shop/../../src/price.js.
func (manifests *packageManifests) pathsOutOfPackages(module importedModule) []string {
	if module.path != "" {
		return joinedPaths(module.folder, strings.TrimPrefix(module.path, module.folder))
	}

	var outside []string

	for _, folder := range manifests.packageFolders(module) {
		for _, name := range joinedPaths(folder, module.inPackage) {
			if movedPath(name, folder, folder) == "" {
				outside = append(outside, name)
			}
		}
	}

	return outside
}

// joinedPaths returns the two paths that a name in a folder can have for Node.js:
// "require" takes it as it is, and a web address has decoded characters and ends
// before a ? and a #.
func joinedPaths(folder, name string) []string {
	address := name
	if end := strings.IndexAny(name, "?#"); end != notFound {
		address = name[:end]
	}

	decoded, decodeError := url.PathUnescape(address)
	if decodeError != nil {
		decoded = address
	}

	return []string{path.Join(folder, name), path.Join(folder, decoded)}
}

// nameOfPackage returns the name in the package.json of a folder, or "".
// TypeScript remembers the files it has read.
func nameOfPackage(program *driver.Program, folder string) string {
	manifest := program.TSProgram.GetPackageJsonInfo(
		shimtspath.RootedFilePathFromNormalized(path.Join(folder, settings.PackageFile)),
	)
	if manifest == nil {
		return ""
	}

	name, _ := manifest.Contents.Name.GetValue()

	return name
}

// foundPath is the path on which TypeScript found a file, before it followed a
// link in node_modules. With "preserveSymlinks" it follows none.
func foundPath(original, resolved shimtspath.RootedFilePath) shimtspath.RootedFilePath {
	return cmp.Or(original, resolved)
}

// realPath returns the path of a file or folder without links. The file system
// of the program remembers it.
func realPath(program *driver.Program, name string) string {
	return program.TSProgram.Host().FS().Realpath(shimtspath.RootedPath(name)).AsString()
}
