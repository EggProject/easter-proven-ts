// Command plugin is the ttsc sidecar of @ts-contracts/plugin. ttsc invokes it
// with the check, build and transform subcommands (transform stage).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/samchon/ttsc/packages/ttsc/driver"
	"github.com/samchon/ttsc/packages/ttsc/driver/diagnosticcompletion"

	"github.com/ts-contracts/plugin/analyze"
	"github.com/ts-contracts/plugin/configuration"
	"github.com/ts-contracts/plugin/diagnostic"
	"github.com/ts-contracts/plugin/smt"
)

const version = "0.1.0"

// The exit codes of the sidecar.
const (
	exitSuccess = 0
	// exitErrors reports diagnostics, a usage error or a program that does not load.
	exitErrors = 2
	// exitInternalFailure reports a failure of the plugin itself after the analysis.
	exitInternalFailure = 3
)

func main() { os.Exit(run(os.Args[1:])) }

func run(arguments []string) int {
	if len(arguments) == 0 {
		fmt.Fprintln(os.Stderr, "@ts-contracts/plugin: command required")

		return exitErrors
	}

	switch arguments[0] {
	case "version", "-v", "--version":
		fmt.Println("@ts-contracts/plugin " + version)

		return exitSuccess
	case "check", "build", "transform":
		return execute(arguments[0], arguments[1:])
	default:
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: unknown command %q\n", arguments[0])

		return exitErrors
	}
}

type flags struct {
	workingDirectory, configurationPath, pluginsJSON, outputDirectory string
	emit                                                              bool
}

func parseFlags(arguments []string) (flags, error) {
	commandFlags := flags{
		workingDirectory:  "",
		configurationPath: "tsconfig.json",
		pluginsJSON:       "",
		outputDirectory:   "",
		emit:              false,
	}

	for _, argument := range arguments {
		key, text, _ := strings.Cut(argument, "=")
		switch key {
		case "--cwd":
			commandFlags.workingDirectory = text
		case "--tsconfig":
			commandFlags.configurationPath = text
		case "--plugins-json":
			commandFlags.pluginsJSON = text
		case "--outDir":
			commandFlags.outputDirectory = text
		case "--emit":
			commandFlags.emit = true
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

func configurationDiagnostic(message string) driver.Diagnostic {
	var reported driver.Diagnostic

	reported.Code = int32(diagnostic.Configuration)
	reported.Message = diagnostic.Message(diagnostic.Configuration, message)
	reported.Severity = driver.SeverityError

	return reported
}

// SolverNotFoundError reports that no z3 binary was found.
type SolverNotFoundError struct {
	Message string
}

func (solverNotFoundError *SolverNotFoundError) Error() string { return solverNotFoundError.Message }

// resolveZ3 picks the solver binary: the z3Path option, then the
// TS_CONTRACTS_Z3 environment variable, then z3 on PATH.
func resolveZ3(program *driver.Program, options configuration.Options, configurationPath string) (string, error) {
	if options.Z3Path != "" {
		text := options.Z3Path
		if !filepath.IsAbs(text) {
			text = filepath.Join(filepath.Dir(configurationPath), text)
		}

		_, accessError := os.Stat(text)
		if accessError != nil {
			return "", &SolverNotFoundError{Message: fmt.Sprintf(`z3 not found at %s (option "z3Path")`, text)}
		}

		return text, nil
	}

	if text, found := program.Env("TS_CONTRACTS_Z3"); found && text != "" {
		_, accessError := os.Stat(text)
		if accessError != nil {
			return "", &SolverNotFoundError{Message: fmt.Sprintf("z3 not found at %s (TS_CONTRACTS_Z3)", text)}
		}

		return text, nil
	}

	text, lookError := exec.LookPath("z3")
	if lookError == nil {
		return text, nil
	}

	return "", &SolverNotFoundError{
		Message: `z3 not found: set the "z3Path" plugin option, the TS_CONTRACTS_Z3 environment variable, ` +
			`or put z3 on PATH`,
	}
}

// loadedProgram is a TypeScript program loaded for a command.
type loadedProgram struct {
	program          *driver.Program
	parseDiagnostics []driver.Diagnostic
}

// loadProgram loads the TypeScript program of the command. A program that
// does not load is reported on stderr.
func loadProgram(commandFlags flags, options *driver.LoadProgramOptions) (*loadedProgram, bool) {
	program, parseDiagnostics, loadError := driver.LoadProgram(
		commandFlags.workingDirectory,
		commandFlags.configurationPath,
		*options,
	)
	if loadError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", loadError)

		return nil, false
	}

	return &loadedProgram{program: program, parseDiagnostics: parseDiagnostics}, true
}

// close releases the program; a failure to release it is reported on stderr.
func (loaded *loadedProgram) close() {
	closeError := loaded.program.Close()
	if closeError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", closeError)
	}
}

func execute(command string, arguments []string) int {
	commandFlags, flagsError := parseFlags(arguments)
	if flagsError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", flagsError)

		return exitErrors
	}

	report := diagnosticcompletion.Capture(command, arguments)

	var pluginDiagnostics []driver.Diagnostic

	options, optionsError := configuration.Parse(commandFlags.pluginsJSON)
	if optionsError != nil {
		// Keep analysing with the defaults so the report is a complete batch,
		// but the build fails on the configuration error.
		pluginDiagnostics = append(pluginDiagnostics, configurationDiagnostic(optionsError.Error()))
		options = configuration.Defaults()
	}

	var loadOptions driver.LoadProgramOptions

	loaded, found := loadProgram(commandFlags, &loadOptions)
	if !found {
		return exitErrors
	}
	defer loaded.close()

	if len(loaded.parseDiagnostics) > 0 {
		report.Report(os.Stderr, func(writer io.Writer) {
			driver.WritePrettyDiagnostics(writer, loaded.parseDiagnostics, commandFlags.workingDirectory)
		})

		return exitErrors
	}

	program := loaded.program

	// TypeScript checks the whole program before the analysis queries types:
	// a type query first leaves the checker without the JSX namespace of .tsx
	// files (tests/fixtures/jsx-diagnostics-order).
	typeScriptDiagnostics := program.Diagnostics()
	result, analysisDiagnostics := analyzeProgram(program, options, commandFlags)
	pluginDiagnostics = append(pluginDiagnostics, analysisDiagnostics...)
	all := append(append([]driver.Diagnostic{}, typeScriptDiagnostics...), pluginDiagnostics...)

	report.Report(
		os.Stderr,
		func(writer io.Writer) { driver.WritePrettyDiagnostics(writer, all, commandFlags.workingDirectory) },
	)

	if driver.CountErrors(pluginDiagnostics) > 0 {
		return exitErrors
	}

	code := write(command, commandFlags, program, result)
	if code != exitSuccess {
		return code
	}

	if driver.CountErrors(typeScriptDiagnostics) > 0 {
		return exitErrors
	}

	return exitSuccess
}

// analyzeProgram runs the analysis and returns its result with the plugin
// diagnostics, the missing solver reported once.
func analyzeProgram(
	program *driver.Program,
	options configuration.Options,
	commandFlags flags,
) (*analyze.Result, []driver.Diagnostic) {
	solver := &smt.Solver{Path: "", Rlimit: options.Rlimit}

	z3, z3Error := resolveZ3(program, options, commandFlags.configurationPath)
	if z3Error != nil {
		solver.Path = filepath.Join(os.TempDir(), "ts-contracts-z3-unavailable")
	} else {
		solver.Path = z3
	}

	result := analyze.New(program, commandFlags.workingDirectory, options, solver).Run()

	var diagnostics []driver.Diagnostic

	missing := z3Error != nil && needsSolver(result)
	if missing {
		diagnostics = append(diagnostics, configurationDiagnostic(z3Error.Error()))
	}

	return result, append(diagnostics, withoutSolverFailures(result.Diagnostics, missing)...)
}

// write runs the output stage of build and transform.
func write(command string, commandFlags flags, program *driver.Program, result *analyze.Result) int {
	switch command {
	case "build":
		return emit(commandFlags, result)
	case "transform":
		return transform(commandFlags, program, result)
	}

	return exitSuccess
}

// needsSolver reports whether any proof was attempted.
func needsSolver(result *analyze.Result) bool {
	for _, reported := range result.Diagnostics {
		if strings.Contains(reported.Message, "the solver failed") {
			return true
		}
	}

	return false
}

// withoutSolverFailures drops per-obligation solver failures when the missing
// solver is already reported once as CP900.
func withoutSolverFailures(diagnostics []driver.Diagnostic, missing bool) []driver.Diagnostic {
	if !missing {
		return diagnostics
	}

	kept := diagnostics[:0:0]
	for _, reported := range diagnostics {
		if !strings.Contains(reported.Message, "the solver failed") {
			kept = append(kept, reported)
		}
	}

	return kept
}

// emit writes JavaScript from the source with runtime checks inserted.
func emit(commandFlags flags, result *analyze.Result) int {
	overlay := driver.NewOverlayFS(driver.DefaultFS())
	for name, text := range result.Rewritten {
		overlay.Set(name, text)
	}

	var loadOptions driver.LoadProgramOptions

	loadOptions.FS = overlay
	loadOptions.ForceEmit = commandFlags.emit
	loadOptions.OutDir = commandFlags.outputDirectory

	loaded, found := loadProgram(commandFlags, &loadOptions)
	if !found {
		return exitErrors
	}
	defer loaded.close()

	_, emitDiagnostics, emitError := loaded.program.EmitAllRaw(nil)
	if emitError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: emit failed: %v\n", emitError)

		return exitInternalFailure
	}

	if len(emitDiagnostics) > 0 {
		driver.WritePrettyDiagnostics(os.Stderr, emitDiagnostics, commandFlags.workingDirectory)

		return exitErrors
	}

	return exitSuccess
}

// transform prints the source-to-source envelope used by bundler adapters.
func transform(commandFlags flags, program *driver.Program, result *analyze.Result) int {
	envelope := struct {
		TypeScript map[string]string `json:"typescript"`
	}{TypeScript: map[string]string{}}
	// Every program source is listed, unchanged ones with their own text:
	// bundler adapters treat a missing entry as a file outside the program
	// and leave it untransformed with a warning.
	for _, file := range program.SourceFiles() {
		name := string(file.FileName())
		if file.IsDeclarationFile || strings.Contains(filepath.ToSlash(name), "/node_modules/") {
			continue
		}

		text, found := result.Rewritten[name]
		if !found {
			text = file.Text()
		}

		envelope.TypeScript[driver.TransformOutputKey(commandFlags.workingDirectory, name)] = text
	}

	data, encodeError := json.Marshal(envelope)
	if encodeError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", encodeError)

		return exitInternalFailure
	}

	fmt.Println(string(data))

	return exitSuccess
}
