package analyze

import (
	"fmt"
	"path"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The proofs rest on what TypeScript checks: that a string is not null, that
// nothing writes to a readonly field. This file refuses a project that switches
// these checks off, puts something else in the place of the library or has
// nothing to check.

// hasCheckedTypes reports whether TypeScript checks the types in a file of the
// project: in JavaScript only when the project or the file asks for it.
func (analyzer *Analyzer) hasCheckedTypes(file *shimast.SourceFile) bool {
	options := analyzer.program.TSProgram.Options()

	return !isJavaScriptFile(file) || options.CheckJs.IsTrue() ||
		file.CheckJsDirective != nil && file.CheckJsDirective.Enabled
}

// reportProgram reports a CP900 diagnostic that belongs to no file.
func (analyzer *Analyzer) reportProgram(message string) {
	analyzer.diagnostics = append(analyzer.diagnostics, ConfigurationDiagnostic(message))
}

// ConfigurationDiagnostic is a CP900 diagnostic that belongs to no file.
func ConfigurationDiagnostic(message string) driver.Diagnostic {
	var reported driver.Diagnostic

	reported.Code = int32(diagnostic.Configuration)
	reported.Message = diagnostic.Message(diagnostic.Configuration, message)
	reported.Severity = driver.SeverityError

	return reported
}

// checkCompilerOptions reports the TypeScript options of the project that
// switch off a check the proofs rely on, the options that "strict" turns on, and
// "noEmitHelpers", with which the program supplies code of the output that nobody
// proves. "noCheck" is no error, because it has no effect (TypeScriptDiagnostics).
func (analyzer *Analyzer) checkCompilerOptions() {
	options := analyzer.program.TSProgram.Options()

	var disabled []string

	for name, enabled := range map[string]bool{
		"noImplicitAny":                options.GetStrictOptionValue(options.NoImplicitAny),
		"noImplicitThis":               options.GetStrictOptionValue(options.NoImplicitThis),
		"strictBindCallApply":          options.GetStrictOptionValue(options.StrictBindCallApply),
		"strictBuiltinIteratorReturn":  options.GetStrictOptionValue(options.StrictBuiltinIteratorReturn),
		"strictFunctionTypes":          options.GetStrictOptionValue(options.StrictFunctionTypes),
		"strictNullChecks":             options.GetStrictOptionValue(options.StrictNullChecks),
		"strictPropertyInitialization": options.GetStrictOptionValue(options.StrictPropertyInitialization),
		"useUnknownInCatchVariables":   options.GetStrictOptionValue(options.UseUnknownInCatchVariables),
	} {
		if !enabled {
			disabled = append(disabled, name)
		}
	}

	if len(disabled) > settings.EmptyLength {
		slices.Sort(disabled)
		analyzer.reportProgram(fmt.Sprintf(
			"the TypeScript configuration switches off %s; the proofs rely on what TypeScript checks with "+
				"these options, so set \"strict\": true and remove what overrides it",
			strings.Join(disabled, ", "),
		))
	}

	if options.NoEmitHelpers.IsTrue() {
		analyzer.reportProgram(
			"the TypeScript configuration sets \"noEmitHelpers\": true, so the JavaScript calls helper functions " +
				"such as __exportStar that TypeScript does not write into it; nobody proves the ones the program " +
				"calls in their place, so remove the option",
		)
	}
}

// checkSources reports a program without a source to prove that TypeScript
// accepts, because its configuration has "references": the check would be green
// and say nothing about the projects listed there. ttsc checks one project in a
// run. TypeScript itself refuses an empty project without "references"; one with
// only declaration files has nothing to prove and passes.
func (analyzer *Analyzer) checkSources() {
	configured := analyzer.program.TSProgram.CommandLine()
	references := configured.ResolvedProjectReferencePaths()

	if len(analyzer.projectFiles.sources) > settings.EmptyLength ||
		len(references) == settings.EmptyLength && len(configured.FileNames()) > settings.EmptyLength {
		return
	}

	checks := make([]string, settings.EmptyLength, len(references))
	for _, reference := range references {
		checks = append(checks, "ttsc check -p "+analyzer.relativePath(string(reference)))
	}

	repair := "name the sources in \"files\" or \"include\""
	if len(checks) > settings.EmptyLength {
		repair = "ttsc checks one project at a time, so check each project under " +
			"\"references\" by itself, in the folder of this configuration: " +
			strings.Join(checks, ", ")
	}

	analyzer.reportProgram("the TypeScript configuration names no source to prove; " + repair)
}

// checkMergedPackages reports each source that is missing in the program because
// TypeScript keeps one file for two packages with the same name and version:
// nobody proves it, and it can be the one that runs. Of two copies of the
// library the order of the root files decides which one TypeScript reads, so a
// missing copy with other contracts is reported like one that it reads.
func (analyzer *Analyzer) checkMergedPackages() {
	for _, kept := range analyzer.program.TSProgram.SourceFiles() {
		for _, missing := range analyzer.missingCopies(kept) {
			if analyzer.needsProof(kept, missing) {
				analyzer.reportProgram(fmt.Sprintf(
					"%s is the source of a second copy of a package, and TypeScript reads only %s, so it is not "+
						"proven; remove one of the copies or set \"deduplicatePackages\": false",
					analyzer.relativePath(string(missing)),
					analyzer.relativeName(kept),
				))
			}

			analyzer.checkSecondLibrary(kept, missing)
		}
	}
}

// missingCopies returns the real paths of the files that are missing in the
// program because TypeScript reads the kept one in their place. With
// "preserveSymlinks" it takes two links to one file for two files; that is no
// copy.
func (analyzer *Analyzer) missingCopies(kept *shimast.SourceFile) []shimtspath.RootedFilePath {
	var copies []shimtspath.RootedFilePath

	for _, name := range analyzer.program.TSProgram.GetRedirectTargets(kept.PathKey()) {
		missing := realPath(analyzer.program, string(name))
		if missing != realPath(analyzer.program, string(kept.FileName())) &&
			!slices.Contains(copies, shimtspath.RootedFilePath(missing)) {
			copies = append(copies, shimtspath.RootedFilePath(missing))
		}
	}

	return copies
}

// checkSecondLibrary reports a file that TypeScript leaves out for a file of
// the library when it belongs to a copy with other contracts.
func (analyzer *Analyzer) checkSecondLibrary(kept *shimast.SourceFile, missing shimtspath.RootedFilePath) {
	if !analyzer.isLibraryFile(kept) || !analyzer.replacesLibrary(missing) {
		return
	}

	analyzer.reportProgram(fmt.Sprintf(
		"%s belongs to a copy of %s that is not the library of this plugin, and TypeScript reads only %s; "+
			"remove the copy, or install the library from the release of the plugin in its place",
		analyzer.relativePath(string(missing)),
		settings.LibraryPackage,
		analyzer.relativeName(kept),
	))
}

// replacesLibrary reports whether the folder of a file that is missing in the
// program holds something else than the library. The copy that an excluded
// package brings for itself is not looked at, as in checkLibrary.
func (analyzer *Analyzer) replacesLibrary(missing shimtspath.RootedFilePath) bool {
	library, installed := installedFolder(string(missing))
	if installed {
		owner := path.Join(library[:strings.LastIndex(library, modulesDirectory)], settings.PackageFile)
		if analyzer.projectFiles.exclusions.packageOf(shimtspath.RootedFilePath(owner)) != "" {
			return false
		}
	}

	folder := path.Dir(string(missing))

	for name, digest := range libraryDigests() {
		if analyzer.hasOtherContracts(path.Join(folder, name), digest) {
			return true
		}
	}

	return false
}

// hasOtherContracts reports whether a file of a copy of the library says something
// else than the one with this digest. A copy can lack the declarations for one kind of
// module, because then no import finds any there, but both kinds need the internal file.
func (analyzer *Analyzer) hasOtherContracts(name, digest string) bool {
	text, exists := analyzer.program.TSProgram.Host().FS().ReadFile(shimtspath.RootedFilePath(name))
	if !exists {
		return path.Base(name) == internalDeclarations
	}

	return LibraryDigest(text) != digest
}

// needsProof reports whether a file that is missing in the program, because
// TypeScript reads the kept one in its place, would be checked if it were
// there. The declaration files and the JavaScript of an installed package are
// not proven in either copy. When a file of the project names the JavaScript by
// a path, the kept file is a source of the project, and the path can be that of
// the missing one. Of an excluded package only the TypeScript source outside
// node_modules is proven, and JSON has nothing to prove.
func (analyzer *Analyzer) needsProof(kept *shimast.SourceFile, missing shimtspath.RootedFilePath) bool {
	installed := analyzer.projectFiles.isInstalled(missing)
	inTypeScript := shimtspath.HasImplementationTSFileExtension(string(missing))

	if analyzer.projectFiles.exclusions.packageOf(missing) != "" {
		return !installed && inTypeScript
	}

	return kept.ScriptKind != shimcore.ScriptKindJSON && (!installed || inTypeScript || analyzer.isProjectFile(kept))
}

// checkJavaScript reports a JavaScript source TypeScript does not check: it
// is compiled into the output, and its type errors stay hidden.
func (analyzer *Analyzer) checkJavaScript(file *shimast.SourceFile) {
	if !isJavaScriptFile(file) || analyzer.hasCheckedTypes(file) {
		return
	}

	analyzer.report(
		file,
		firstStatement(file),
		diagnostic.Configuration,
		"TypeScript does not check the types of this JavaScript file; the proofs rely on its checks, "+
			"so set \"checkJs\": true or write the file in TypeScript",
	)
}

// checkLibrary reports each import of the library, in any file of the
// program, that finds something else: another version, a copy with other
// conditions, a file that "paths" names or a "declare module" of the project.
// The contracts of such a library check nothing. The files of the library are
// held to the same: the library is only whole with its own internal file. Only
// the files of an excluded package that nobody analyses may bring another one.
func (analyzer *Analyzer) checkLibrary() {
	for _, file := range analyzer.program.TSProgram.SourceFiles() {
		if isStandardLibraryFile(file) ||
			!analyzer.isProjectFile(file) && analyzer.projectFiles.exclusions.packageOf(file.FileName()) != "" {
			continue
		}

		analyzer.checkLibraryImports(file)
		analyzer.checkLibraryAdditions(file)

		// The imports of a declaration file bring only types.
		if analyzer.isProjectFile(file) {
			analyzer.checkLibraryScripts(file)
		}
	}
}

// checkLibraryImports checks the imports of one file, for checkLibrary.
func (analyzer *Analyzer) checkLibraryImports(file *shimast.SourceFile) {
	partOfLibrary := analyzer.isLibraryFile(file)

	for _, specifier := range file.Imports() {
		if partOfLibrary || namesLibrary(specifier.Text()) {
			analyzer.checkLibraryImport(file, specifier)
		}
	}
}

// namesLibrary reports whether a module specifier names the library or a file
// in it.
func namesLibrary(specifier string) bool {
	return specifier == settings.LibraryPackage || strings.HasPrefix(specifier, settings.LibraryPackage+"/")
}

// checkLibraryImport reports a module specifier that has to find a file of
// the library and finds another one. TypeScript reports a specifier that
// finds nothing.
func (analyzer *Analyzer) checkLibraryImport(file *shimast.SourceFile, specifier *shimast.Node) {
	symbol := analyzer.checker.GetSymbolAtLocation(specifier)
	if symbol == nil {
		return
	}

	var found string

	for _, declaration := range symbol.Declarations() {
		declaring := sourceFileOf(declaration)
		if declaration.Kind == shimast.KindSourceFile && analyzer.isLibraryFile(declaring) {
			return
		}

		found = analyzer.relativeName(declaring)
	}

	analyzer.report(file, specifier, diagnostic.Configuration, fmt.Sprintf(
		"%q is declared in %s, which is not the library of this plugin, so its contracts would check nothing; "+
			"install %s from the release of the plugin, and remove the \"paths\" entry, the \"declare module\" "+
			"or the copy that replaces it, "+
			"or name the installed package that brings its own copy in \"exclude\"",
		specifier.Text(),
		found,
		settings.LibraryPackage,
	))
}
