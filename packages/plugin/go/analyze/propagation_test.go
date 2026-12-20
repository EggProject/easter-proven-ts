package analyze

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/ts-contracts/plugin/config"
	"github.com/ts-contracts/plugin/internal/testenv"
	"github.com/ts-contracts/plugin/smt"
)

// analyzeSource analyses one TypeScript module held in memory, in a virtual
// project inside the repository so that @ts-contracts/types resolves.
func analyzeSource(t *testing.T, source string) []string {
	t.Helper()
	solverPath := testenv.Z3(t)
	directory := filepath.Join(testenv.RepoRoot(), "tests", "go-virtual-project")
	overlay := driver.NewOverlayFS(driver.DefaultFS())
	overlay.Set(filepath.Join(directory, "tsconfig.json"), `{"compilerOptions":{"strict":true,"target":"ES2022","module":"commonjs","rootDir":"src"},"files":["src/main.ts"]}`)
	overlay.Set(filepath.Join(directory, "src", "main.ts"), "import type { NonNegative } from \"@ts-contracts/types\";\n"+source)
	program, parseDiagnostics, loadError := driver.LoadProgram(directory, filepath.Join(directory, "tsconfig.json"), driver.LoadProgramOptions{FS: overlay})
	if loadError != nil {
		t.Fatal(loadError)
	}
	if len(parseDiagnostics) > 0 {
		t.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}
	defer program.Close()
	for _, diagnostic := range program.Diagnostics() {
		t.Fatalf("TypeScript error in the test source: %s", diagnostic.Message)
	}
	result := New(program, directory, config.Options{Rlimit: config.DefaultRlimit}, &smt.Solver{Path: solverPath, Rlimit: config.DefaultRlimit}).Run()
	messages := make([]string, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		messages = append(messages, diagnostic.Message)
	}
	return messages
}

func expectMessages(t *testing.T, messages []string, want ...string) {
	t.Helper()
	if len(messages) != len(want) {
		t.Fatalf("want %d diagnostics, got %d:\n%s", len(want), len(messages), strings.Join(messages, "\n"))
	}
	for index, fragment := range want {
		if !strings.Contains(messages[index], fragment) {
			t.Errorf("diagnostic %d does not contain %q:\n%s", index, fragment, messages[index])
		}
	}
}

// TestGenericCallPropagatesTheArgument verifies that id(x) carries the facts
// of x, and that the result is still the same value: id(x) - 1 is disproved.
func TestGenericCallPropagatesTheArgument(t *testing.T) {
	messages := analyzeSource(t, `
function id<T>(value: T): T { return value; }
export function proven(x: NonNegative): NonNegative { return id(x); }
export function wrong(x: NonNegative): NonNegative { return id(x) - 1; }
`)
	expectMessages(t, messages, "[CP100] Contract violated: return value of wrong")
}

// TestGenericCallWithCallbackIsNotPropagated verifies that a type parameter
// that also flows through a callback gives no facts (never a false proof).
func TestGenericCallWithCallbackIsNotPropagated(t *testing.T) {
	messages := analyzeSource(t, `
function apply<T>(value: T, change: (input: T) => T): T { return change(value); }
export function f(x: NonNegative): NonNegative { return apply(x, (input: number): number => input - 5); }
`)
	expectMessages(t, messages, "[CP200] Contract not proven for return value of f")
}

// TestArrayLiteralElementsAreTheListedValues verifies the element facts of an
// array literal and that an index beyond its length is not trusted.
func TestArrayLiteralElementsAreTheListedValues(t *testing.T) {
	messages := analyzeSource(t, `
export function inBounds(x: NonNegative, y: NonNegative): NonNegative { const xs = [x, y]; return xs[1]; }
export function outOfBounds(x: NonNegative): NonNegative { const xs = [x]; return xs[1]; }
`)
	expectMessages(t, messages, "xs[1] (index not proven in bounds)")
}

// TestArrayFactsNeedAConstantReadOnlyArray verifies that an array mentioned
// anywhere it could change (a method call, an assignment, an alias) has no facts.
func TestArrayFactsNeedAConstantReadOnlyArray(t *testing.T) {
	messages := analyzeSource(t, `
export function pushed(x: NonNegative): NonNegative { const xs = [x]; xs.push(-1); return xs[0]; }
export function aliased(x: NonNegative): NonNegative { const xs = [x]; const ys = xs; ys[0] = -1; return xs[0]; }
export function reassigned(x: NonNegative): NonNegative { let xs = [x]; return xs[0]; }
`)
	expectMessages(t, messages, "return value of pushed", "return value of aliased", "return value of reassigned")
}

// TestMapCarriesTheCallbackContract verifies both directions of map: every
// element is proven against the callback's parameter contract, and every
// result element carries the callback's return contract.
func TestMapCarriesTheCallbackContract(t *testing.T) {
	messages := analyzeSource(t, `
function half(value: NonNegative): NonNegative { return value / 2; }
export function proven(x: NonNegative): NonNegative { const xs = [x]; const ys = xs.map((v: NonNegative): NonNegative => half(v)); return ys[0]; }
export function wrongArgument(x: NonNegative): NonNegative { const xs = [x - 1]; const ys = xs.map((v: NonNegative): NonNegative => v); return x; }
`)
	expectMessages(t, messages, "[CP100] Contract violated: argument v of the map callback in wrongArgument")
}

// TestLetLosesTheFactOnReassignment verifies the state of a let through
// branches, reassignment and loops.
func TestLetLosesTheFactOnReassignment(t *testing.T) {
	messages := analyzeSource(t, `
export function merged(x: NonNegative, y: NonNegative, c: boolean): NonNegative { let r = x; if (c) { r = y; } return r; }
export function minus(x: NonNegative, c: boolean): NonNegative { let r = x; if (c) { r = x - 1; } return r; }
export function loop(x: NonNegative, n: number): NonNegative { let r = x; while (r < n) { r = r * 2; } return r; }
`)
	expectMessages(t, messages, "[CP100] Contract violated: return value of minus", "r (assigned in a loop")
}

// TestCallArgumentsAreProven verifies call-site obligations with guards.
func TestCallArgumentsAreProven(t *testing.T) {
	messages := analyzeSource(t, `
function half(value: NonNegative): NonNegative { return value / 2; }
export function guarded(raw: string): NonNegative { const n = Number(raw); return n >= 0 && n < Infinity ? half(n) : 0; }
export function unguarded(raw: string): NonNegative { return half(Number(raw)); }
export function negative(): NonNegative { return half(-2); }
`)
	expectMessages(t, messages, "[CP200] Contract not proven for argument value of half in unguarded", "[CP100] Contract violated: argument value of half in negative")
}

// TestScanScope verifies the names the scope scan marks as volatile and as
// unstable arrays.
func TestScanScope(t *testing.T) {
	messages := analyzeSource(t, `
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
	expectMessages(t, messages, "a (assigned in a nested function)")
}
