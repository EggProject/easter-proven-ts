// Command plugin is the ttsc sidecar of @easter-proven-ts/plugin. ttsc invokes it
// with the check, build and transform subcommands (transform stage).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	"github.com/samchon/ttsc/packages/ttsc/driver"
	"github.com/samchon/ttsc/packages/ttsc/driver/diagnosticcompletion"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/solvers"
)

// The exit codes of the sidecar.
const (
	exitSuccess = 0
	// exitErrors reports diagnostics, a usage error or a program that does not load.
	exitErrors = 2
	// exitInternalFailure reports a failure of the plugin itself after the analysis.
	exitInternalFailure = 3
)

// The positions in the command line of the sidecar.
const (
	// argumentsStart skips the path of the executable in os.Args.
	argumentsStart = 1
	// commandPosition is the subcommand; its options follow it.
	commandPosition = 0
	optionsStart    = 1
)

// The commands that analyse a program.
const (
	// checkCommand only reports.
	checkCommand = "check"
	// buildCommand writes JavaScript.
	buildCommand = "build"
	// transformCommand prints the TypeScript with the runtime checks.
	transformCommand = "transform"
)

// noErrors is the number of errors of a program without one.
const noErrors = 0

// sourceMapExtension ends the name of the source map of a file.
const sourceMapExtension = ".map"

func main() { os.Exit(run(os.Args[argumentsStart:])) }

// failureLog writes the messages of the sidecar to the standard error stream,
// each on a line of its own after the name of the plugin.
func failureLog() *log.Logger {
	// No date, time or source file before a message.
	const plainMessages = 0

	return log.New(os.Stderr, settings.PluginPackage+": ", plainMessages)
}

// printOutput writes the output of a command to the standard output stream.
// ttsc reads that output, so a failed write fails the command.
func printOutput(text string) int {
	_, writeError := fmt.Println(text)
	if writeError != nil {
		failureLog().Printf("writing the output failed: %v", writeError)

		return exitInternalFailure
	}

	return exitSuccess
}

func run(arguments []string) int {
	if len(arguments) == settings.EmptyLength {
		failureLog().Print("command required")

		return exitErrors
	}

	command, options := arguments[commandPosition], arguments[optionsStart:]
	switch command {
	case "version", "-v", "--version":
		return printOutput(settings.PluginPackage + " " + settings.PluginVersion)
	case checkCommand, buildCommand, transformCommand:
		return execute(command, options)
	default:
		failureLog().Printf("unknown command %q", command)

		return exitErrors
	}
}

type flags struct {
	workingDirectory, configurationPath, pluginsJSON, outputDirectory string
	emit                                                              bool
}

// flagSetters stores the value of each option the sidecar reads.
func flagSetters() map[string]func(commandFlags *flags, text string) {
	return map[string]func(commandFlags *flags, text string){
		"--cwd":          func(commandFlags *flags, text string) { commandFlags.workingDirectory = text },
		"--tsconfig":     func(commandFlags *flags, text string) { commandFlags.configurationPath = text },
		"--plugins-json": func(commandFlags *flags, text string) { commandFlags.pluginsJSON = text },
		"--outDir":       func(commandFlags *flags, text string) { commandFlags.outputDirectory = text },
		"--emit":         func(commandFlags *flags, _ string) { commandFlags.emit = true },
	}
}

func parseFlags(arguments []string) (flags, error) {
	commandFlags := flags{
		workingDirectory:  "",
		configurationPath: settings.ConfigurationFile,
		pluginsJSON:       "",
		outputDirectory:   "",
		emit:              false,
	}
	setters := flagSetters()

	for _, argument := range arguments {
		key, text, _ := strings.Cut(argument, "=")
		// ttsc passes options for other stages too; the sidecar ignores them.
		if set, found := setters[key]; found {
			set(&commandFlags, text)
		}
	}

	if commandFlags.workingDirectory == "" {
		workingDirectory, workingDirectoryError := os.Getwd()
		if workingDirectoryError != nil {
			return commandFlags, fmt.Errorf("the working directory is unknown: %w", workingDirectoryError)
		}

		commandFlags.workingDirectory = workingDirectory
	}

	if !filepath.IsAbs(commandFlags.configurationPath) {
		commandFlags.configurationPath = filepath.Join(commandFlags.workingDirectory, commandFlags.configurationPath)
	}

	return commandFlags, nil
}

// applyOutputFlags gives a program the options of the command line that decide where
// TypeScript writes JavaScript. The analysis needs them too: a program starts from
// that folder, and looks for its packages there.
func applyOutputFlags(commandFlags flags, options *driver.LoadProgramOptions) {
	options.ForceEmit = commandFlags.emit
	options.OutDir = commandFlags.outputDirectory
}

// loadProgram loads the TypeScript program of the command. A program that does not
// load is reported on stderr. With an error in the configuration ttsc gives no program
// and no failure, only the diagnostics, so they are looked at here, before a caller can
// use or close the program.
func loadProgram(
	commandFlags flags,
	options *driver.LoadProgramOptions,
	report diagnosticcompletion.Request,
) (*driver.Program, bool) {
	// Of a tsconfig.json that an adapter wrote outside of the project, ttsc gives the one that it
	// stands for: TypeScript looks for the packages of "types" from its folder.
	options.SemanticConfigPath = os.Getenv(driver.SemanticConfigPathEnv)

	program, parseDiagnostics, loadError := driver.LoadProgram(
		commandFlags.workingDirectory,
		commandFlags.configurationPath,
		*options,
	)
	if loadError != nil {
		failureLog().Print(loadError)

		return nil, false
	}

	if len(parseDiagnostics) > settings.EmptyLength {
		report.Report(os.Stderr, func(writer io.Writer) {
			driver.WritePrettyDiagnostics(writer, parseDiagnostics, commandFlags.workingDirectory)
		})

		return nil, false
	}

	return program, true
}

// closeProgram releases a program; a failure to release it is reported on stderr.
func closeProgram(program *driver.Program) {
	closeError := program.Close()
	if closeError != nil {
		failureLog().Print(closeError)
	}
}

func execute(command string, arguments []string) int {
	commandFlags, flagsError := parseFlags(arguments)
	if flagsError != nil {
		failureLog().Print(flagsError)

		return exitErrors
	}

	report := diagnosticcompletion.Capture(command, arguments)
	options, pluginDiagnostics := parseOptions(commandFlags.pluginsJSON)

	var loadOptions driver.LoadProgramOptions

	files := newReadOnceFiles()
	loadOptions.FS = files
	applyOutputFlags(commandFlags, &loadOptions)

	program, found := loadProgram(commandFlags, &loadOptions, report)
	if !found {
		return exitErrors
	}
	defer closeProgram(program)

	questions := noteQuestions(program)

	// The solver has no path until a verified copy exists, and runs nothing without one.
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	analyzer := analyzerFor(command, analyze.New(program, commandFlags.workingDirectory, options, solver))
	typeScriptDiagnostics := analyzer.TypeScriptDiagnostics()
	result, binary, analysisDiagnostics := analyzeProgram(analyzer, solver, commandFlags)
	pluginDiagnostics = append(pluginDiagnostics, analysisDiagnostics...)
	stopping := driver.CountErrors(
		stoppingOutput(command, program, typeScriptDiagnostics, pluginDiagnostics),
	)

	typeScriptDiagnostics = append(typeScriptDiagnostics,
		unwrittenDeclarationErrors(command, program, analyzer, typeScriptDiagnostics, stopping)...)
	all := slices.Concat(typeScriptDiagnostics, pluginDiagnostics)

	report.Report(
		os.Stderr,
		func(writer io.Writer) { driver.WritePrettyDiagnostics(writer, all, commandFlags.workingDirectory) },
	)

	if stopping > noErrors {
		return exitErrors
	}

	warnings := warningsOf(typeScriptDiagnostics, pluginDiagnostics)

	code := write(command, commandFlags, program, files, questions, result, binary, warnings)
	if code == exitSuccess && driver.CountErrors(typeScriptDiagnostics) > noErrors {
		return exitErrors
	}

	return code
}

// unwrittenDeclarationErrors returns the errors of the declaration files that are
// not among the known ones, when the command has to look for them.
func unwrittenDeclarationErrors(
	command string,
	program *driver.Program,
	analyzer *analyze.Analyzer,
	known []driver.Diagnostic,
	stopping int,
) []driver.Diagnostic {
	if !asksForDeclarationErrors(command, program, stopping) {
		return nil
	}

	return asEmitted(program, analyzer.DeclarationErrors(known))
}

// asksForDeclarationErrors reports whether the command has to look for the errors
// of the declaration files itself. The emit of build reports them, when it is
// reached. A bundler writes no declaration file, so transform does not look for
// them; only with "noEmit" TypeScript itself reports them in every command.
func asksForDeclarationErrors(command string, program *driver.Program, stopping int) bool {
	if program.TSProgram.Options().NoEmit.IsTrue() {
		return true
	}

	return command == checkCommand || (command == buildCommand && stopping > noErrors)
}

// warningsOf returns the diagnostics that a successful transform hands to a
// bundler: those of the plugin, which are only warnings where a command writes.
// ttsc shows nothing else of a transform that succeeds. With an error of
// TypeScript the command fails after it wrote; ttsc then shows the printed
// output with every diagnostic, but only while the envelope has none.
func warningsOf(typeScriptDiagnostics, pluginDiagnostics []driver.Diagnostic) []driver.Diagnostic {
	if driver.CountErrors(typeScriptDiagnostics) > noErrors {
		return nil
	}

	return pluginDiagnostics
}

// analyzerFor makes the analyzer of a command insert runtime checks only when the
// command writes them.
func analyzerFor(command string, analyzer *analyze.Analyzer) *analyze.Analyzer {
	if command == checkCommand {
		return analyzer.WithoutRuntimeChecks()
	}

	return analyzer
}

// stoppingOutput returns the diagnostics whose errors stop a command before it
// writes: those of the plugin, and with "noEmitOnError" those of TypeScript when
// the command writes JavaScript. The compiler that writes it cannot decide that:
// it does not see an error that the project hides.
func stoppingOutput(
	command string,
	program *driver.Program,
	typeScriptDiagnostics, pluginDiagnostics []driver.Diagnostic,
) []driver.Diagnostic {
	if command == buildCommand && program.TSProgram.Options().NoEmitOnError.IsTrue() {
		return slices.Concat(typeScriptDiagnostics, pluginDiagnostics)
	}

	return pluginDiagnostics
}

// parseOptions reads the plugin options. Invalid options are a diagnostic,
// and the analysis goes on with the defaults so the report is a complete
// batch, but the build fails on the configuration error.
func parseOptions(pluginsJSON string) (configuration.Options, []driver.Diagnostic) {
	options, optionsError := configuration.Parse(pluginsJSON)
	if optionsError != nil {
		return configuration.Defaults(), []driver.Diagnostic{analyze.ConfigurationDiagnostic(optionsError.Error())}
	}

	return options, nil
}

// analyzeProgram runs the analysis and returns its result, the verified z3
// binary and the plugin diagnostics. The binary is the one of the plugin's
// own platform package, verified against the digests compiled into the
// plugin (package solvers); when it is missing or differs, the build stops
// with one CP900, and no solver runs. The solver runs from a private copy of
// the package, made at the first query while its bytes are hashed
// (solvers.Binary.Isolate), which is removed when the analysis is done. A run
// without a query makes no copy, and the package is verified at its end.
func analyzeProgram(
	analyzer *analyze.Analyzer,
	solver *smt.Solver,
	commandFlags flags,
) (*analyze.Result, *solvers.Binary, []driver.Diagnostic) {
	// Not the folder of the tsconfig.json: the adapter for Vite writes one outside of the project
	// for "resolve.alias", and ttsc then gives the folder of the project beside it.
	projectDirectory := driver.PluginConfigBaseDir(commandFlags.workingDirectory, commandFlags.configurationPath)
	binary, solverError := solvers.Locate(solvers.Z3, projectDirectory)
	copied := &solverCopy{packaged: binary, isolated: nil, solverError: solverError}

	if solverError == nil {
		solver.OpenAtFirstQuery(copied.open)

		defer copied.remove()
	}

	result := analyzer.Run()
	if result.PackagesError != nil {
		failureLog().Print(result.PackagesError)
	}

	solverError = copied.verified()
	if solverError == nil {
		return result, binary, result.Diagnostics
	}

	return result, nil, append(
		[]driver.Diagnostic{analyze.ConfigurationDiagnostic("z3 solver unavailable: " + solverError.Error())},
		withoutSolverFailures(result.Diagnostics)...,
	)
}

// solverCopy is the private copy of the solver, which a run makes at its first
// query.
type solverCopy struct {
	// solverError is why the plugin cannot use the solver, or nil.
	solverError error
	// packaged is the binary in its package, and isolated the copy, or nil.
	packaged, isolated *solvers.Binary
}

// open makes the copy and returns its executable.
func (copied *solverCopy) open() (string, error) {
	copied.isolated, copied.solverError = copied.packaged.Isolate()
	if copied.solverError != nil {
		return "", fmt.Errorf("copying the solver: %w", copied.solverError)
	}

	return copied.isolated.Executable, nil
}

// verified is why the plugin cannot use the solver, or nil. The copy was checked
// while it was made; without one, the files of the package are checked here.
func (copied *solverCopy) verified() error {
	if copied.solverError != nil || copied.isolated != nil {
		return copied.solverError
	}

	verifyError := copied.packaged.Verify()
	if verifyError != nil {
		return fmt.Errorf("checking the solver: %w", verifyError)
	}

	return nil
}

// remove removes the copy, if there is one; a failure to remove it is reported on
// stderr.
func (copied *solverCopy) remove() {
	if copied.isolated == nil {
		return
	}

	removeError := copied.isolated.Remove()
	if removeError != nil {
		failureLog().Print(removeError)
	}
}

// write runs the output stage of build and transform.
func write(
	command string,
	commandFlags flags,
	analysed *driver.Program,
	files *readOnceFiles,
	questions *askedQuestions,
	result *analyze.Result,
	binary *solvers.Binary,
	warnings []driver.Diagnostic,
) int {
	switch command {
	case buildCommand:
		return emit(commandFlags, analysed, files, result)
	case transformCommand:
		graph := programGraph(analysed, commandFlags, questions)

		return transform(commandFlags, graph, result, binary, warnings)
	}

	return exitSuccess
}

// withoutSolverFailures drops the per-obligation solver failures of a solver
// that is missing or not the pinned one, which is reported once as CP900. Only an
// obligation can fail so: the message of another code can show source text with
// the same words.
func withoutSolverFailures(diagnostics []driver.Diagnostic) []driver.Diagnostic {
	kept := make([]driver.Diagnostic, settings.EmptyLength, len(diagnostics))
	for _, reported := range diagnostics {
		if reported.Code != int32(diagnostic.Unproven) || !strings.Contains(reported.Message, "the solver failed") {
			kept = append(kept, reported)
		}
	}

	return kept
}

// loadRewritten loads the program again with the runtime checks inserted. It takes
// every file without them from the analysed program, so the packages of a project
// are not parsed a second time, and reads the files that the analysed program read.
func loadRewritten(
	commandFlags flags, analysed *driver.Program, files *readOnceFiles, result *analyze.Result,
) (*driver.Program, bool) {
	overlay := driver.NewOverlayFS(files)
	for name, text := range result.Rewritten {
		overlay.Set(name, text)
	}

	var loadOptions driver.LoadProgramOptions

	loadOptions.FS = overlay
	loadOptions.LendFrom = analysed
	applyOutputFlags(commandFlags, &loadOptions)

	// The first program answered the request of ttsc for a report.
	var noRequest diagnosticcompletion.Request

	return loadProgram(commandFlags, &loadOptions, noRequest)
}

// emit writes JavaScript from the source with runtime checks inserted, and the declarations
// from the source without them.
func emit(commandFlags flags, analysed *driver.Program, files *readOnceFiles, result *analyze.Result) int {
	rewritten, found := loadRewritten(commandFlags, analysed, files, result)
	if !found {
		return exitErrors
	}
	defer closeProgram(rewritten)

	status := writeOutput(commandFlags, analysed, rewritten, func(name string) bool {
		return !isDeclarationOutput(name)
	})
	options := analysed.TSProgram.Options()

	if status != exitSuccess || !options.GetEmitDeclarations() {
		return status
	}

	// The checks have types of their own, and a declaration of an exported value would show
	// them, so the declarations come from the source as it is written.
	return writeOutput(commandFlags, analysed, analysed, isDeclarationOutput)
}

// writeOutput writes the files of a program that belong to an output. Its errors are reported
// at their places in the analysed program.
func writeOutput(commandFlags flags, analysed, program *driver.Program, belongs func(name string) bool) int {
	writeFile := func(name shimtspath.RootedFilePath, text string, _ *shimcompiler.WriteFileData) error {
		if !belongs(string(name)) {
			return nil
		}

		writeError := driver.DefaultWriteFile(string(name), text)
		if writeError != nil {
			return fmt.Errorf("write %s: %w", name, writeError)
		}

		return nil
	}

	_, emitDiagnostics, emitError := program.EmitAllRaw(writeFile)
	if emitError != nil {
		failureLog().Printf("emit failed: %v", emitError)

		return exitInternalFailure
	}

	if len(emitDiagnostics) > settings.EmptyLength {
		driver.WritePrettyDiagnostics(os.Stderr, asEmitted(analysed, emitDiagnostics), commandFlags.workingDirectory)

		return exitErrors
	}

	return exitSuccess
}

// isDeclarationOutput reports whether TypeScript writes a declaration, or its map, to a file.
func isDeclarationOutput(name string) bool {
	name = strings.TrimSuffix(name, sourceMapExtension)

	return strings.HasSuffix(name, ".d.ts") || strings.HasSuffix(name, ".d.mts") || strings.HasSuffix(name, ".d.cts")
}

// envelopeDiagnostic is a diagnostic in the envelope of a transform, in the form
// ttsc reads (ITtscCompilerDiagnostic).
type envelopeDiagnostic struct {
	Start     *int   `json:"start,omitempty"`
	Length    *int   `json:"length,omitempty"`
	File      string `json:"file"`
	Category  string `json:"category"`
	Message   string `json:"messageText"`
	Line      int    `json:"line,omitempty"`
	Character int    `json:"character,omitempty"`
	Code      int32  `json:"code"`
}

// envelopeDiagnostics writes diagnostics in the form of the envelope. The category
// follows from the severity, because ttsc fails a build only for an error: one
// that is written as a warning would pass.
func envelopeDiagnostics(reported []driver.Diagnostic) []envelopeDiagnostic {
	written := make([]envelopeDiagnostic, settings.EmptyLength, len(reported))
	for _, one := range reported {
		category := "warning"
		if one.IsError() {
			category = "error"
		}

		written = append(written, envelopeDiagnostic{
			Start:     one.Start,
			Length:    one.Length,
			File:      one.File,
			Category:  category,
			Message:   one.Message,
			Line:      one.Line,
			Character: one.Column,
			Code:      one.Code,
		})
	}

	return written
}

// hostInput is what ttsc asks of a file outside of the project that a result rests on.
type hostInput struct{ digest, realPath string }

// hostInputs returns the files that a result rests on: those of the solver binary and
// those of the installed packages whose code was read. An empty digest or real path is
// that of a file that is not there.
func hostInputs(result *analyze.Result, binary *solvers.Binary) map[string]hostInput {
	inputs := map[string]hostInput{}
	for name, digest := range binary.Digests {
		inputs[name] = hostInput{digest: digest, realPath: binary.RealPaths[name]}
	}

	for name, digest := range result.PackageFiles {
		name = filepath.FromSlash(name)

		resolved, resolveError := filepath.EvalSymlinks(name)
		if resolveError != nil {
			resolved = ""
		}

		inputs[name] = hostInput{digest: digest, realPath: resolved}
	}

	return inputs
}

// textOrNull is the witness of ttsc for a host input, which is null for a file that is
// not there.
func textOrNull(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// asEmitted returns the errors as an emit of the analysed program reports them: at
// their places in the source of the user, because the text with the runtime checks
// moves what follows a check, and with the repair that TypeScript suggests. The emit
// writes nothing and covers only the files that have an error. An error that it does
// not have, such as a file that cannot be written, stays as it is.
func asEmitted(analysed *driver.Program, reported []driver.Diagnostic) []driver.Diagnostic {
	wanted := errorsWithoutPlaces(reported)
	emitted := slices.DeleteFunc(emitAgain(analysed, reported), func(one driver.Diagnostic) bool {
		return !wanted[withoutPlace(&one)]
	})
	replaced := errorsWithoutPlaces(emitted)

	return append(emitted, slices.DeleteFunc(reported, func(one driver.Diagnostic) bool {
		return replaced[withoutPlace(&one)]
	})...)
}

// emitAgain returns the errors of an emit of the files that have an error. It writes
// nothing.
func emitAgain(analysed *driver.Program, reported []driver.Diagnostic) []driver.Diagnostic {
	files := map[string]bool{}
	for _, one := range reported {
		files[one.File] = true
	}

	// With these options TypeScript stops before it makes a declaration file.
	compilerOptions := analysed.TSProgram.Options()
	noEmit, noEmitOnError := compilerOptions.NoEmit, compilerOptions.NoEmitOnError
	compilerOptions.NoEmit, compilerOptions.NoEmitOnError = shimcore.TSFalse, shimcore.TSFalse

	defer func() { compilerOptions.NoEmit, compilerOptions.NoEmitOnError = noEmit, noEmitOnError }()

	var emitted []driver.Diagnostic

	for _, file := range analysed.TSProgram.SourceFiles() {
		if !files[string(file.FileName())] {
			continue
		}

		_, found, emitError := analysed.EmitFile(nil, file, discard)
		if emitError != nil {
			failureLog().Printf("emit failed: %v", emitError)
		}

		emitted = append(emitted, found...)
	}

	return emitted
}

// errorWithoutPlace is what an error keeps when the text around it changes.
type errorWithoutPlace struct {
	file, message string
	code          int32
}

func withoutPlace(one *driver.Diagnostic) errorWithoutPlace {
	return errorWithoutPlace{file: one.File, message: one.Message, code: one.Code}
}

// errorsWithoutPlaces returns the set of the errors.
func errorsWithoutPlaces(reported []driver.Diagnostic) map[errorWithoutPlace]bool {
	set := make(map[errorWithoutPlace]bool, len(reported))
	for _, one := range reported {
		set[withoutPlace(&one)] = true
	}

	return set
}

// discard writes no file.
func discard(shimtspath.RootedFilePath, string, *shimcompiler.WriteFileData) error {
	return nil
}

// transform prints the source-to-source envelope used by bundler adapters. The graph
// has the files of the program and what the analysis asked for (programGraph). It
// declares the files of the solver binary and those of the installed packages whose
// code was read as host inputs with their digests and real paths, the proof ttsc
// asks of a host input, so a bundler that keeps transform results runs the plugin
// again, and checks the binary again, when one of them changes.
func transform(
	commandFlags flags,
	graph *driver.TransformGraph,
	result *analyze.Result,
	binary *solvers.Binary,
	warnings []driver.Diagnostic,
) int {
	inputs := hostInputs(result, binary)
	envelope := struct {
		Graph              *driver.TransformGraph `json:"graph"`
		TypeScript         map[string]string      `json:"typescript"`
		HostInputHashes    map[string]*string     `json:"hostInputHashes"`
		HostInputRealpaths map[string]*string     `json:"hostInputRealpaths"`
		HostInputs         []string               `json:"hostInputs"`
		Diagnostics        []envelopeDiagnostic   `json:"diagnostics"`
	}{
		Graph:              graph,
		TypeScript:         map[string]string{},
		HostInputHashes:    map[string]*string{},
		HostInputRealpaths: map[string]*string{},
		HostInputs:         slices.Sorted(maps.Keys(inputs)),
		Diagnostics:        envelopeDiagnostics(warnings),
	}

	for name, input := range inputs {
		envelope.HostInputHashes[name] = textOrNull(input.digest)
		envelope.HostInputRealpaths[name] = textOrNull(input.realPath)
	}

	// Every analysed file is listed, unchanged ones with their own text:
	// bundler adapters treat a missing entry as a file outside the program
	// and leave it untransformed with a warning.
	for _, file := range result.Files {
		name := string(file.FileName())

		text, found := result.Rewritten[name]
		if !found {
			text = file.Text()
		}

		envelope.TypeScript[driver.TransformOutputKey(commandFlags.workingDirectory, name)] = text
	}

	data, encodeError := json.Marshal(envelope)
	if encodeError != nil {
		failureLog().Print(encodeError)

		return exitInternalFailure
	}

	return printOutput(string(data))
}
