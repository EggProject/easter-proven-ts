package analyze

import (
	"cmp"
	"path"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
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

// unreadPackage returns the real folder of a package of the project that an
// import can run while TypeScript reads a file of another package in its place,
// or "". Nobody reads the JavaScript in it.
func (files *projectFiles) unreadPackage(importing *shimast.SourceFile, found foundModule) string {
	read, inPackage := installedFolder(string(found.path))
	if !inPackage || namesPath(found.specifier) {
		return ""
	}

	for _, module := range importedModules(files.program, importing, found.specifier) {
		if own := files.ownPackage(module, realPath(files.program, read)); own != "" {
			return own
		}
	}

	return ""
}

// ownPackage returns the real folder of the first package of the project that an
// import can run, other than the one that TypeScript reads, or "". A nearer
// folder hides it only when it holds what the import names.
func (files *projectFiles) ownPackage(module importedModule, read string) string {
	folders := packageFolders(files.program, module)

	first := slices.IndexFunc(folders, func(folder string) bool {
		found := realPath(files.program, folder)

		return found != read && files.isOwnFolder(found)
	})
	if first == notFound || slices.ContainsFunc(folders[:first], func(nearer string) bool {
		return holds(files.program, nearer, module.inPackage)
	}) {
		return ""
	}

	return realPath(files.program, folders[first])
}

// holds reports whether every runner ends its search in a folder of a package,
// because it has the file. When "exports" of its package.json does not name the
// file, Node.js stops with an error and Rollup goes on to the next folder.
func holds(program *driver.Program, folder, inPackage string) bool {
	fields := packageFields(program, folder)
	if !hasExports(fields) {
		return loadedFile(program, path.Join(folder, inPackage)) != ""
	}

	return slices.ContainsFunc(targetsOf(fields["exports"], entryOf(inPackage)), func(target string) bool {
		return fileExists(program, path.Join(folder, target))
	})
}

// isOwnFolder reports whether a real folder belongs to the project: it is under
// no folder named node_modules and not of an excluded package.
func (files *projectFiles) isOwnFolder(folder string) bool {
	inside := folder + "/"
	_, installed := installedPackage(inside)

	return !installed && files.exclusions.packageAt(inside) == ""
}

// packageFolders returns the folders in which a runner looks for the package of a
// module, the nearest first: node_modules/<name> in each folder above, or only
// the package around it when that has this name itself and "exports".
func packageFolders(program *driver.Program, module importedModule) []string {
	if module.packageName == "" {
		return nil
	}

	if around := nearestManifest(program, module.folder); nameOfPackage(program, around) == module.packageName &&
		hasExports(packageFields(program, around)) {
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
