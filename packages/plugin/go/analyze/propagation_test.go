package analyze

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/ts-contracts/plugin/configuration"
	"github.com/ts-contracts/plugin/internal/testenvironment"
	"github.com/ts-contracts/plugin/smt"
)

// analyzeSource analyses one TypeScript module held in memory, in a virtual
// project inside the repository so that @ts-contracts/types resolves.
func analyzeSource(test *testing.T, source string) []string {
	test.Helper()
	solverPath := testenvironment.Z3(test)
	directory := filepath.Join(testenvironment.RepositoryRoot(), "tests", "go-virtual-project")
	overlay := driver.NewOverlayFS(driver.DefaultFS())
	overlay.Set(
		filepath.Join(directory, "tsconfig.json"),
		`{"compilerOptions":{"strict":true,"target":"ES2022","module":"commonjs","rootDir":"src"},"files":["src/main.ts"]}`,
	)
	overlay.Set(
		filepath.Join(directory, "src", "main.ts"),
		"import type { NonNegative } from \"@ts-contracts/types\";\n"+source,
	)

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory,
		filepath.Join(directory, "tsconfig.json"),
		driver.LoadProgramOptions{FS: overlay},
	)
	if loadError != nil {
		test.Fatal(loadError)
	}

	if len(parseDiagnostics) > 0 {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	defer program.Close()

	for _, typeScriptDiagnostic := range program.Diagnostics() {
		test.Fatalf("TypeScript error in the test source: %s", typeScriptDiagnostic.Message)
	}

	result := New(
		program,
		directory,
		configuration.Options{Rlimit: configuration.DefaultRlimit},
		&smt.Solver{Path: solverPath, Rlimit: configuration.DefaultRlimit},
	).Run()

	messages := make([]string, 0, len(result.Diagnostics))
	for _, reported := range result.Diagnostics {
		messages = append(messages, reported.Message)
	}

	return messages
}

func expectMessages(test *testing.T, messages []string, want ...string) {
	test.Helper()

	if len(messages) != len(want) {
		test.Fatalf("want %d diagnostics, got %d:\n%s", len(want), len(messages), strings.Join(messages, "\n"))
	}

	for index, fragment := range want {
		if !strings.Contains(messages[index], fragment) {
			test.Errorf("diagnostic %d does not contain %q:\n%s", index, fragment, messages[index])
		}
	}
}

// TestGenericCallPropagatesTheArgument verifies that id(x) carries the facts
// of x, and that the result is still the same value: id(x) - 1 is disproved.
func TestGenericCallPropagatesTheArgument(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function id<T>(value: T): T { return value; }
export function proven(x: NonNegative): NonNegative { return id(x); }
export function wrong(x: NonNegative): NonNegative { return id(x) - 1; }
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")
}

// TestGenericCallWithCallbackIsNotPropagated verifies that a type parameter
// that also flows through a callback gives no facts (never a false proof).
func TestGenericCallWithCallbackIsNotPropagated(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function apply<T>(value: T, change: (input: T) => T): T { return change(value); }
export function f(x: NonNegative): NonNegative { return apply(x, (input: number): number => input - 5); }
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value of f")
}

// TestArrayLiteralElementsAreTheListedValues verifies the element facts of an
// array literal and that an index beyond its length is not trusted.
func TestArrayLiteralElementsAreTheListedValues(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function inBounds(x: NonNegative, y: NonNegative): NonNegative { const xs = [x, y]; return xs[1]; }
export function outOfBounds(x: NonNegative): NonNegative { const xs = [x]; return xs[1]; }
`)
	expectMessages(test, messages, "xs[1] (index not proven in bounds)")
}

// TestArrayFactsNeedAConstantReadOnlyArray verifies that an array mentioned
// anywhere it could change (a method call, an assignment, an alias) has no facts.
func TestArrayFactsNeedAConstantReadOnlyArray(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function pushed(x: NonNegative): NonNegative { const xs = [x]; xs.push(-1); return xs[0]; }
export function aliased(x: NonNegative): NonNegative { const xs = [x]; const ys = xs; ys[0] = -1; return xs[0]; }
export function reassigned(x: NonNegative): NonNegative { let xs = [x]; return xs[0]; }
`)
	expectMessages(test, messages, "return value of pushed", "return value of aliased", "return value of reassigned")
}

// TestMapCarriesTheCallbackContract verifies both directions of map: every
// element is proven against the callback's parameter contract, and every
// result element carries the callback's return contract.
func TestMapCarriesTheCallbackContract(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function half(value: NonNegative): NonNegative { return value / 2; }
export function proven(x: NonNegative): NonNegative { const xs = [x]; const ys = xs.map((v: NonNegative): NonNegative => half(v)); return ys[0]; }
export function wrongArgument(x: NonNegative): NonNegative { const xs = [x - 1]; const ys = xs.map((v: NonNegative): NonNegative => v); return x; }
`)
	expectMessages(test, messages, "[CP100] Contract violated: argument v of the map callback in wrongArgument")
}

// TestLetLosesTheFactOnReassignment verifies the state of a let through
// branches, reassignment and loops.
func TestLetLosesTheFactOnReassignment(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function merged(x: NonNegative, y: NonNegative, c: boolean): NonNegative { let r = x; if (c) { r = y; } return r; }
export function minus(x: NonNegative, c: boolean): NonNegative { let r = x; if (c) { r = x - 1; } return r; }
export function loop(x: NonNegative, n: number): NonNegative { let r = x; while (r < n) { r = r * 2; } return r; }
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of minus", "r (assigned in a loop")
}

// TestCallArgumentsAreProven verifies call-site obligations with guards.
func TestCallArgumentsAreProven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function half(value: NonNegative): NonNegative { return value / 2; }
export function guarded(raw: string): NonNegative { const n = Number(raw); return n >= 0 && n < Infinity ? half(n) : 0; }
export function unguarded(raw: string): NonNegative { return half(Number(raw)); }
export function negative(): NonNegative { return half(-2); }
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for argument value of half in unguarded",
		"[CP100] Contract violated: argument value of half in negative",
	)
}

// TestScanScope verifies the names the scope scan marks as volatile and as
// unstable arrays.
func TestScanScope(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function f(x: NonNegative): NonNegative {
  let a = x;
  const xs = [x];
  const ys = [x];
  const set = (): void => { a = -1; };
  set();
  for (const v of xs) { if (v > 1) { return v; } }
  return xs.length > 0 && ys[0] > 5 ? ys[0] : a;
}
`)
	// a is volatile, so the last return is not proven; xs and ys stay tracked.
	expectMessages(test, messages, "a (assigned in a nested function)")
}
