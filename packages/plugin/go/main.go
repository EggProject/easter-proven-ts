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
	"github.com/ts-contracts/plugin/config"
	"github.com/ts-contracts/plugin/diag"
	"github.com/ts-contracts/plugin/smt"
)

const version = "0.1.0"

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "@ts-contracts/plugin: command required")
		return 2
	}
	switch args[0] {
	case "version", "-v", "--version":
		fmt.Println("@ts-contracts/plugin " + version)
		return 0
	case "check", "build", "transform":
		return execute(args[0], args[1:])
	default:
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: unknown command %q\n", args[0])
		return 2
	}
}

type flags struct {
	cwd, tsconfig, pluginsJSON, outDir string
	emit                               bool
}

func parseFlags(args []string) flags {
	f := flags{tsconfig: "tsconfig.json"}
	for _, a := range args {
		k, v, _ := strings.Cut(a, "=")
		switch k {
		case "--cwd":
			f.cwd = v
		case "--tsconfig":
			f.tsconfig = v
		case "--plugins-json":
			f.pluginsJSON = v
		case "--outDir":
			f.outDir = v
		case "--emit":
			f.emit = true
		}
	}
	if f.cwd == "" {
		f.cwd, _ = os.Getwd()
	}
	if !filepath.IsAbs(f.tsconfig) {
		f.tsconfig = filepath.Join(f.cwd, f.tsconfig)
	}
	return f
}

func configError(msg string) driver.Diagnostic {
	return driver.Diagnostic{Code: int32(diag.Configuration), Message: diag.Message(diag.Configuration, msg), Severity: driver.SeverityError}
}

// resolveZ3 picks the solver binary: the z3Path option, then the
// TS_CONTRACTS_Z3 environment variable, then z3 on PATH.
func resolveZ3(prog *driver.Program, opts config.Options, tsconfig string) (string, error) {
	if opts.Z3Path != "" {
		p := opts.Z3Path
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(tsconfig), p)
		}
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf(`z3 not found at %s (option "z3Path")`, p)
		}
		return p, nil
	}
	if p, ok := prog.Env("TS_CONTRACTS_Z3"); ok && p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("z3 not found at %s (TS_CONTRACTS_Z3)", p)
		}
		return p, nil
	}
	if p, err := exec.LookPath("z3"); err == nil {
		return p, nil
	}
	return "", errors.New(`z3 not found: set the "z3Path" plugin option, the TS_CONTRACTS_Z3 environment variable, or put z3 on PATH`)
}

func execute(command string, args []string) int {
	f := parseFlags(args)
	report := diagnosticcompletion.Capture(command, args)
	var pluginDiags []driver.Diagnostic
	opts, err := config.Parse(f.pluginsJSON)
	if err != nil {
		// Keep analysing with the defaults so the report is a complete batch,
		// but the build fails on the configuration error.
		pluginDiags = append(pluginDiags, configError(err.Error()))
		opts = config.Options{Rlimit: config.DefaultRlimit}
	}
	prog, parseDiags, err := driver.LoadProgram(f.cwd, f.tsconfig, driver.LoadProgramOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", err)
		return 2
	}
	defer prog.Close()
	if len(parseDiags) > 0 {
		report.Report(os.Stderr, func(w io.Writer) { driver.WritePrettyDiagnostics(w, parseDiags, f.cwd) })
		return 2
	}
	solver := &smt.Solver{Rlimit: opts.Rlimit}
	z3, z3Err := resolveZ3(prog, opts, f.tsconfig)
	if z3Err != nil {
		solver.Path = filepath.Join(os.TempDir(), "ts-contracts-z3-unavailable")
	} else {
		solver.Path = z3
	}
	res := analyze.New(prog, f.cwd, opts, solver).Run()
	missing := z3Err != nil && needsSolver(res)
	if missing {
		pluginDiags = append(pluginDiags, configError(z3Err.Error()))
	}
	pluginDiags = append(pluginDiags, withoutSolverFailures(res.Diagnostics, missing)...)
	tsDiags := prog.Diagnostics()
	all := append(append([]driver.Diagnostic{}, tsDiags...), pluginDiags...)
	report.Report(os.Stderr, func(w io.Writer) { driver.WritePrettyDiagnostics(w, all, f.cwd) })
	if driver.CountErrors(pluginDiags) > 0 {
		return 2
	}
	switch command {
	case "build":
		if code := emit(f, res); code != 0 {
			return code
		}
	case "transform":
		if code := transform(f, prog, res); code != 0 {
			return code
		}
	}
	if driver.CountErrors(tsDiags) > 0 {
		return 2
	}
	return 0
}

// needsSolver reports whether any proof was attempted.
func needsSolver(res *analyze.Result) bool {
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "the solver failed") {
			return true
		}
	}
	return false
}

// withoutSolverFailures drops per-obligation solver failures when the missing
// solver is already reported once as CP900.
func withoutSolverFailures(diags []driver.Diagnostic, missing bool) []driver.Diagnostic {
	if !missing {
		return diags
	}
	out := diags[:0:0]
	for _, d := range diags {
		if !strings.Contains(d.Message, "the solver failed") {
			out = append(out, d)
		}
	}
	return out
}

// emit writes JavaScript from the source with runtime checks inserted.
func emit(f flags, res *analyze.Result) int {
	overlay := driver.NewOverlayFS(driver.DefaultFS())
	for name, text := range res.Rewritten {
		overlay.Set(name, text)
	}
	prog, _, err := driver.LoadProgram(f.cwd, f.tsconfig, driver.LoadProgramOptions{FS: overlay, ForceEmit: f.emit, OutDir: f.outDir})
	if err != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", err)
		return 2
	}
	defer prog.Close()
	_, emitDiags, err := prog.EmitAllRaw(nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: emit failed: %v\n", err)
		return 3
	}
	if len(emitDiags) > 0 {
		driver.WritePrettyDiagnostics(os.Stderr, emitDiags, f.cwd)
		return 2
	}
	return 0
}

// transform prints the source-to-source envelope used by bundler adapters.
func transform(f flags, prog *driver.Program, res *analyze.Result) int {
	out := struct {
		TypeScript map[string]string `json:"typescript"`
	}{TypeScript: map[string]string{}}
	// Every program source is listed, unchanged ones with their own text:
	// bundler adapters treat a missing entry as a file outside the program
	// and leave it untransformed with a warning.
	for _, file := range prog.SourceFiles() {
		name := string(file.FileName())
		if file.IsDeclarationFile || strings.Contains(filepath.ToSlash(name), "/node_modules/") {
			continue
		}
		text, ok := res.Rewritten[name]
		if !ok {
			text = file.Text()
		}
		out.TypeScript[driver.TransformOutputKey(f.cwd, name)] = text
	}
	data, err := json.Marshal(out)
	if err != nil {
		fmt.Fprintf(os.Stderr, "@ts-contracts/plugin: %v\n", err)
		return 3
	}
	fmt.Println(string(data))
	return 0
}
