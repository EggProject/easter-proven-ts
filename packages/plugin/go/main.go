// Command plugin is the ttsc sidecar of @ts-contracts/plugin. ttsc invokes it
// with the check, build and transform subcommands (transform stage).
package main

import (
	"encoding/json"
	"errors"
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

func main() { os.Exit(run(os.Args[1:])) }

func run(arguments []string) int {
	if len(arguments) == 0 {
		fmt.Fprintln(os.Stderr, "@ts-contracts/plugin: command required")

		return 2
	}

	switch arguments[0] {
	case "version", "-v", "--version":
		fmt.Println("@ts-contracts/plugin " + version)

		return 0
	case "check", "build", "transform":
		return execute(arguments[0], arguments[1:])
	default:
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: unknown command %q\n", arguments[0])

		return 2
	}
}

type flags struct {
	workingDirectory, configurationPath, pluginsJSON, outputDirectory string
	emit                                                              bool
}

func parseFlags(arguments []string) flags {
	commandFlags := flags{configurationPath: "tsconfig.json"}

	for _, text := range arguments {
		key, text, _ := strings.Cut(text, "=")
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
		commandFlags.workingDirectory, _ = os.Getwd()
	}

	if !filepath.IsAbs(commandFlags.configurationPath) {
		commandFlags.configurationPath = filepath.Join(commandFlags.workingDirectory, commandFlags.configurationPath)
	}

	return commandFlags
}

func configError(message string) driver.Diagnostic {
	return driver.Diagnostic{
		Code:     int32(diagnostic.Configuration),
		Message:  diagnostic.Message(diagnostic.Configuration, message),
		Severity: driver.SeverityError,
	}
}

// resolveZ3 picks the solver binary: the z3Path option, then the
// TS_CONTRACTS_Z3 environment variable, then z3 on PATH.
func resolveZ3(program *driver.Program, options configuration.Options, configurationPath string) (string, error) {
	if options.Z3Path != "" {
		text := options.Z3Path
		if !filepath.IsAbs(text) {
			text = filepath.Join(filepath.Dir(configurationPath), text)
		}

		if _, resolveZ3Error := os.Stat(text); resolveZ3Error != nil {
			return "", fmt.Errorf(`z3 not found at %s (option "z3Path")`, text)
		}

		return text, nil
	}

	if text, found := program.Env("TS_CONTRACTS_Z3"); found && text != "" {
		if _, resolveZ3Error := os.Stat(text); resolveZ3Error != nil {
			return "", fmt.Errorf("z3 not found at %s (TS_CONTRACTS_Z3)", text)
		}

		return text, nil
	}

	if text, resolveZ3Error := exec.LookPath("z3"); resolveZ3Error == nil {
		return text, nil
	}

	return "", errors.New(
		`z3 not found: set the "z3Path" plugin option, the TS_CONTRACTS_Z3 environment variable, or put z3 on PATH`,
	)
}

func execute(command string, arguments []string) int {
	commandFlags := parseFlags(arguments)
	report := diagnosticcompletion.Capture(command, arguments)

	var pluginDiagnostics []driver.Diagnostic

	options, executeError := configuration.Parse(commandFlags.pluginsJSON)
	if executeError != nil {
		// Keep analysing with the defaults so the report is a complete batch,
		// but the build fails on the configuration error.
		pluginDiagnostics = append(pluginDiagnostics, configError(executeError.Error()))
		options = configuration.Options{Rlimit: configuration.DefaultRlimit}
	}

	program, parseDiagnostics, executeError := driver.LoadProgram(
		commandFlags.workingDirectory,
		commandFlags.configurationPath,
		driver.LoadProgramOptions{},
	)
	if executeError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", executeError)

		return 2
	}
	defer program.Close()

	if len(parseDiagnostics) > 0 {
		report.Report(os.Stderr, func(element io.Writer) {
			driver.WritePrettyDiagnostics(element, parseDiagnostics, commandFlags.workingDirectory)
		})

		return 2
	}

	solver := &smt.Solver{Rlimit: options.Rlimit}

	z3, z3Error := resolveZ3(program, options, commandFlags.configurationPath)
	if z3Error != nil {
		solver.Path = filepath.Join(os.TempDir(), "ts-contracts-z3-unavailable")
	} else {
		solver.Path = z3
	}

	result := analyze.New(program, commandFlags.workingDirectory, options, solver).Run()

	missing := z3Error != nil && needsSolver(result)
	if missing {
		pluginDiagnostics = append(pluginDiagnostics, configError(z3Error.Error()))
	}

	pluginDiagnostics = append(pluginDiagnostics, withoutSolverFailures(result.Diagnostics, missing)...)
	typeScriptDiagnostics := program.Diagnostics()
	all := append(append([]driver.Diagnostic{}, typeScriptDiagnostics...), pluginDiagnostics...)

	report.Report(
		os.Stderr,
		func(element io.Writer) { driver.WritePrettyDiagnostics(element, all, commandFlags.workingDirectory) },
	)

	if driver.CountErrors(pluginDiagnostics) > 0 {
		return 2
	}

	switch command {
	case "build":
		if code := emit(commandFlags, result); code != 0 {
			return code
		}
	case "transform":
		if code := transform(commandFlags, program, result); code != 0 {
			return code
		}
	}

	if driver.CountErrors(typeScriptDiagnostics) > 0 {
		return 2
	}

	return 0
}

// needsSolver reports whether any proof was attempted.
func needsSolver(result *analyze.Result) bool {
	for _, declaration := range result.Diagnostics {
		if strings.Contains(declaration.Message, "the solver failed") {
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

	out := diagnostics[:0:0]
	for _, declaration := range diagnostics {
		if !strings.Contains(declaration.Message, "the solver failed") {
			out = append(out, declaration)
		}
	}

	return out
}

// emit writes JavaScript from the source with runtime checks inserted.
func emit(commandFlags flags, result *analyze.Result) int {
	overlay := driver.NewOverlayFS(driver.DefaultFS())
	for name, text := range result.Rewritten {
		overlay.Set(name, text)
	}

	program, _, emitError := driver.LoadProgram(
		commandFlags.workingDirectory,
		commandFlags.configurationPath,
		driver.LoadProgramOptions{FS: overlay, ForceEmit: commandFlags.emit, OutDir: commandFlags.outputDirectory},
	)
	if emitError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", emitError)

		return 2
	}
	defer program.Close()

	_, emitDiagnostics, emitError := program.EmitAllRaw(nil)
	if emitError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: emit failed: %v\n", emitError)

		return 3
	}

	if len(emitDiagnostics) > 0 {
		driver.WritePrettyDiagnostics(os.Stderr, emitDiagnostics, commandFlags.workingDirectory)

		return 2
	}

	return 0
}

// transform prints the source-to-source envelope used by bundler adapters.
func transform(commandFlags flags, program *driver.Program, result *analyze.Result) int {
	out := struct {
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

		out.TypeScript[driver.TransformOutputKey(commandFlags.workingDirectory, name)] = text
	}

	data, transformError := json.Marshal(out)
	if transformError != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", transformError)

		return 3
	}

	fmt.Println(string(data))

	return 0
}
