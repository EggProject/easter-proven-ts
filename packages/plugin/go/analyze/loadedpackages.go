package analyze

import (
	"cmp"
	"path"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript looks for types first, in every folder node_modules above a file,
// and for a package without any it takes those of another one: of @types, or of
// a package with the same name further up. Node.js runs the nearest folder
// node_modules/<name> (https://nodejs.org/api/esm.html, PACKAGE_RESOLVE). This
// file finds that folder.

// typesScope is the start of the name of a package that has only the types of
// another one. The types of @market/shop are in @types/market__shop.
const (
	typesScope     = "@types/"
	scopeSeparator = "__"
)

// unreadPackage returns the real folder of a package of the project that an
// import runs while TypeScript reads a file of another package in its place, or
// "". Nobody reads the JavaScript in it.
func (files *projectFiles) unreadPackage(importing *shimast.SourceFile, found foundModule) string {
	read, inPackage := installedFolder(string(found.path))
	if !inPackage || namesPath(found.specifier) {
		return ""
	}

	for _, loaded := range loadedFolders(files.program, importing, packageOfImport(found.specifier, found.path)) {
		folder := realPath(files.program, loaded)
		if folder != realPath(files.program, read) && files.isOwnFolder(folder) {
			return folder
		}
	}

	return ""
}

// isOwnFolder reports whether a real folder belongs to the project: it is under
// no folder named node_modules and not of an excluded package.
func (files *projectFiles) isOwnFolder(folder string) bool {
	inside := folder + "/"
	_, installed := installedPackage(inside)

	return !installed && files.exclusions.packageAt(inside) == ""
}

// loadedFolders returns the folder that Node.js loads for a package in a file.
// It starts from the real path of the file, and with --preserve-symlinks from
// the name that TypeScript gives the file with "preserveSymlinks", so there can
// be two.
func loadedFolders(program *driver.Program, importing *shimast.SourceFile, name string) []string {
	fileName := string(importing.FileName())

	var folders []string

	for _, start := range []string{fileName, realPath(program, fileName)} {
		if folder := nearestPackage(program, start, name); folder != "" {
			folders = append(folders, folder)
		}
	}

	return folders
}

// nearestPackage returns the first folder node_modules/<name> above a file, or
// "".
func nearestPackage(program *driver.Program, fileName, name string) string {
	files := program.TSProgram.Host().FS()

	for folder, below := path.Dir(fileName), fileName; folder != below; folder, below = path.Dir(folder), folder {
		found := path.Join(folder, settings.NodeModules, name)
		if files.DirectoryExists(shimtspath.RootedDirectoryPath(found)) {
			return found
		}
	}

	return ""
}

// packageOfImport returns the name of the package that a module specifier
// names. The specifier #shop is an entry of "imports" in a package.json, which
// can lead to a package: to the one that the types TypeScript found belong to.
func packageOfImport(specifier string, found shimtspath.RootedFilePath) string {
	if !strings.HasPrefix(specifier, "#") {
		name, _ := installedPackage(modulesDirectory + specifier)

		return name
	}

	name, _ := installedPackage(string(found))

	typed, onlyTypes := strings.CutPrefix(name, typesScope)
	if scope, inScope, scoped := strings.Cut(typed, scopeSeparator); onlyTypes && scoped {
		return "@" + scope + "/" + inScope
	}

	return typed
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
