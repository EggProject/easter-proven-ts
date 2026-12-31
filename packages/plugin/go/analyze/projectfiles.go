package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// projectFiles are the files of a program that belong to the project itself.
// Whoever writes the project writes them too, so nothing in them is believed
// that TypeScript or the plugin does not check.
//
// TypeScript sources always belong to it, also in a folder named node_modules,
// because a project can have such a folder of its own. JavaScript and
// declaration files belong to it, unless their real path is under a folder
// named node_modules and no file of the project names them by a path: then they
// look like files of an installed package. In tsconfig.json, "files", "include"
// and a path in "types" name a file. An entry of "paths" and a folder of
// "typeRoots" do not: projects lead to the declarations of installed packages
// with them. The real path counts, because npm links the package of a workspace
// into node_modules. JSON belongs to nobody: it has no code to prove.
type projectFiles struct {
	program    *driver.Program
	exclusions *exclusions
	manifests  *packageManifests
	// configurations are the ones of TypeScript that a bundler can find.
	configurations *nearerConfigurations
	// unread holds the result of unreadPlace.
	unread map[askedImport]*importedPlace
	// sources are the files the plugin analyses.
	sources map[*shimast.SourceFile]bool
	// declarations are the declaration files, which describe JavaScript.
	declarations map[*shimast.SourceFile]bool
	// analysed are the real paths of the sources and of the JavaScript that
	// TypeScript writes for them, or nil until somebody asks (isAnalysed).
	analysed map[string]bool
	// found are all of them in the order they are found; their imports are
	// followed.
	found []*shimast.SourceFile
}

// findProjectFiles looks for the files of the project in a program.
func findProjectFiles(program *driver.Program, options configuration.Options) *projectFiles {
	manifests := newPackageManifests(program)
	files := &projectFiles{
		program:        program,
		exclusions:     newExclusions(program, manifests, options),
		manifests:      manifests,
		configurations: newNearerConfigurations(program.TSProgram.Host().FS()),
		unread:         map[askedImport]*importedPlace{},
		sources:        map[*shimast.SourceFile]bool{},
		declarations:   map[*shimast.SourceFile]bool{},
		analysed:       nil,
		found:          nil,
	}

	for _, file := range program.TSProgram.SourceFiles() {
		if !file.IsDeclarationFile && !isJavaScriptFile(file) || !files.isInstalled(file.FileName()) {
			files.add(file)
		}
	}

	for _, name := range program.TSProgram.CommandLine().FileNames() {
		files.add(program.TSProgram.GetSourceFile(name))
	}

	files.addTypes()

	for next := settings.FirstElement; next < len(files.found); next++ {
		files.addImported(files.found[next])
		files.addReferenced(files.found[next])
	}

	return files
}

// add makes a file one of the project, when no rule gives it to somebody else:
// to TypeScript, or to an excluded package. The declaration files of a project
// under "references" are files of the project: TypeScript takes the source in
// their place, and with "disableSourceOfProjectReferenceRedirect" nothing
// compares the two.
func (files *projectFiles) add(file *shimast.SourceFile) {
	if file == nil || files.has(file) || isStandardLibraryFile(file) || file.ScriptKind == shimcore.ScriptKindJSON {
		return
	}

	// Of an excluded package only the TypeScript source outside node_modules is
	// part of the project.
	canBeExcluded := file.IsDeclarationFile || isJavaScriptFile(file) || files.isInstalled(file.FileName())

	if canBeExcluded && files.exclusions.packageOf(file.FileName()) != "" {
		return
	}

	if file.IsDeclarationFile {
		files.declarations[file] = true
	} else {
		files.sources[file] = true
	}

	files.found = append(files.found, file)
}

// isInstalled reports whether the real path of a file is under a folder named
// node_modules. TypeScript names a file by its real path in most cases, but
// not with "preserveSymlinks". The files of one folder can differ: each can be a
// link of its own.
func (files *projectFiles) isInstalled(name shimtspath.RootedFilePath) bool {
	_, installed := installedPackage(realPath(files.program, string(name)))

	return installed
}

// fileNamingTypes is the file TypeScript takes for the one that names the
// entries of "types" in tsconfig.json (InferredTypesContainingFile in
// module/util.go of its source); no such file exists.
const fileNamingTypes = "__inferred type names__.ts"

// addTypes adds the files that "types" of tsconfig.json names by their paths.
// TypeScript resolves the entries as if a file in the folder of tsconfig.json
// named them.
func (files *projectFiles) addTypes() {
	program := files.program.TSProgram
	naming := program.CommandLine().BaseDirectory().ResolveFile(fileNamingTypes).AsPath()
	entries := program.GetResolvedTypeReferenceDirectives()[program.CaseSensitivity().PathKey(naming)]

	for entry, resolved := range entries {
		if namesPath(entry.Name) && resolved.IsResolved() {
			files.add(program.GetSourceFile(resolved.ResolvedFileName))
		}
	}
}

// addImported adds the files that a file imports by their paths, with a
// relative or absolute module specifier.
func (files *projectFiles) addImported(file *shimast.SourceFile) {
	for _, specifier := range moduleSpecifiers(files.program, file) {
		if namesPath(specifier.Text()) {
			files.add(findModule(files.program, file, specifier).file)
		}
	}
}

// addReferenced adds the files that a file names by their paths in a comment
// /// <reference />.
func (files *projectFiles) addReferenced(file *shimast.SourceFile) {
	program := files.program.TSProgram

	for _, reference := range file.ReferencedFiles {
		files.add(program.GetSourceFileFromReference(file, reference))
	}

	for _, reference := range file.TypeReferenceDirectives {
		resolved := program.GetResolvedTypeReferenceDirectiveFromTypeReferenceDirective(reference, file)
		if namesPath(reference.FileName) && resolved != nil && resolved.IsResolved() {
			files.add(program.GetSourceFile(resolved.ResolvedFileName))
		}
	}
}

// isUnreadJavaScript reports whether an import finds JavaScript of the project
// that is not in the program, so that neither TypeScript nor the plugin reads
// it.
func (files *projectFiles) isUnreadJavaScript(found foundModule) bool {
	return found.file == nil && found.name.HasJSFileExtension() && files.isOwnModule(found)
}

// isOwnModule reports whether the file an import finds is one of the project,
// by the rules of projectFiles, also when it is not in the program.
func (files *projectFiles) isOwnModule(found foundModule) bool {
	isOwn := namesPath(found.specifier) || !files.isInstalled(found.name) ||
		found.name.HasImplementationTSFileExtension()

	return isOwn && files.exclusions.packageOf(found.name) == ""
}

// has reports whether a file belongs to the project.
func (files *projectFiles) has(file *shimast.SourceFile) bool {
	return files.sources[file] || files.declarations[file]
}

// namesPath reports whether a specifier names a file by its path, relative or
// absolute, and not a package.
func namesPath(specifier string) bool { return shimtspath.IsExternalModuleNameRelative(specifier) }
