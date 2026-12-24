package analyze

import (
	"path"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// ownDeclarations returns the declaration files of the project itself. Whoever
// writes the project writes them too, so nothing in them is believed that
// TypeScript or the plugin does not check. A folder named node_modules makes
// no file an installed one when a file of the project reaches it by its path,
// or when the folder is a symbolic link to a place outside, as npm makes it for a
// package of a workspace. A real folder in node_modules that is reached by the
// name of the package looks like an installed package and counts as one.
func ownDeclarations(program *driver.Program, options configuration.Options) map[*shimast.SourceFile]bool {
	search := &declarationSearch{
		program:         program,
		options:         options,
		packageResolver: newPackages(),
		installed:       map[string]bool{},
		own:             map[*shimast.SourceFile]bool{},
		open:            nil,
	}

	for _, file := range program.TSProgram.SourceFiles() {
		if isAnalysed(program, options, file) {
			search.open = append(search.open, file)
		} else if !search.isInstalled(file) {
			search.add(file)
		}
	}

	for next := settings.FirstElement; next < len(search.open); next++ {
		for _, reached := range search.reachedByPath(search.open[next]) {
			search.add(reached)
		}
	}

	return search.own
}

// declarationSearch is the state of ownDeclarations.
type declarationSearch struct {
	program         *driver.Program
	packageResolver *packages
	// installed remembers for each directory under a node_modules whether its
	// real path is under one too.
	installed map[string]bool
	// own are the declaration files of the project found so far.
	own map[*shimast.SourceFile]bool
	// open are the files whose imports are followed: the analysed files, and
	// the declaration files of the project in the order they are found.
	open    []*shimast.SourceFile
	options configuration.Options
}

// add makes a file a declaration file of the project, when it can be one.
func (search *declarationSearch) add(file *shimast.SourceFile) {
	if !search.own[file] && search.canBeOwn(file) {
		search.own[file] = true
		search.open = append(search.open, file)
	}
}

// canBeOwn reports whether a file is a declaration file that no rule gives to
// somebody else: to TypeScript, or to an excluded package, whose functions
// return unknown values. The declarations of a project under "references" are
// own ones: TypeScript takes the source in their place, and with
// "disableSourceOfProjectReferenceRedirect" nothing compares the two.
func (search *declarationSearch) canBeOwn(file *shimast.SourceFile) bool {
	return file != nil && file.IsDeclarationFile && !isStandardLibraryFile(file) &&
		!search.options.Excluded(search.packageResolver.dependencyPackage(string(file.FileName())))
}

// isInstalled reports whether the real path of a file is under a folder named
// node_modules. TypeScript names a file by its real path in most cases, but
// not with "preserveSymlinks".
func (search *declarationSearch) isInstalled(file *shimast.SourceFile) bool {
	name := string(file.FileName())

	_, installed := installedPackage(name)
	if !installed {
		return false
	}

	directory := path.Dir(name)
	if known, found := search.installed[directory]; found {
		return known
	}

	realPath := search.program.TSProgram.Host().FS().Realpath(file.FileName().AsPath())
	_, search.installed[directory] = installedPackage(realPath.AsString())

	return search.installed[directory]
}

// reachedByPath returns the files that a file names by their paths: with a
// relative or absolute module specifier, or with /// <reference path="..." />.
// A name that finds no file of the program gives nil.
func (search *declarationSearch) reachedByPath(file *shimast.SourceFile) []*shimast.SourceFile {
	var reached []*shimast.SourceFile

	for _, specifier := range file.Imports() {
		if shimtspath.IsExternalModuleNameRelative(specifier.Text()) {
			reached = append(reached, importedFile(search.program, file, specifier))
		}
	}

	for _, reference := range file.ReferencedFiles {
		reached = append(reached, search.program.TSProgram.GetSourceFileFromReference(file, reference))
	}

	return reached
}

// importedFile returns the file of the program that a module specifier finds,
// or nil.
func importedFile(program *driver.Program, file *shimast.SourceFile, specifier *shimast.Node) *shimast.SourceFile {
	resolved := program.TSProgram.GetResolvedModuleFromModuleSpecifier(file, specifier)
	if resolved == nil {
		return nil
	}

	return program.TSProgram.GetSourceFileForResolvedModule(resolved)
}
