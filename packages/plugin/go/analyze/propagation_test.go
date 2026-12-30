package analyze_test

import (
	"path/filepath"
	"strings"
	"testing"

	shimcompiler "github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// analyzeSource analyses one TypeScript module held in memory, in a virtual
// project inside the repository so that @easter-proven-ts/types resolves. It
// returns the messages of the errors: the warning of an await has tests of its
// own (settling_internal_test.go).
func analyzeSource(test *testing.T, source string) []string {
	test.Helper()

	result := analyzeResult(test, source)

	messages := make([]string, settings.EmptyLength, len(result.Diagnostics))
	for _, reported := range result.Diagnostics {
		if reported.IsError() {
			messages = append(messages, reported.Message)
		}
	}

	return messages
}

// analyzeResult is analyzeSource with the whole result: the rewritten module
// as well as the diagnostics.
func analyzeResult(test *testing.T, source string) *analyze.Result {
	test.Helper()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}

	return analyzeWithSolver(test, source, solver)
}

// libraryImport imports every contract of the library; the test sources use
// them without importing them.
const libraryImport = "import type { NonEmptyString, Percent, PositiveInteger, PositiveOrZeroInteger, " +
	"PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n"

// analyzeWithSolver is analyzeResult with the given solver.
func analyzeWithSolver(test *testing.T, source string, solver *smt.Solver) *analyze.Result {
	test.Helper()

	return analyzeModule(test, libraryImport+source, solver)
}

// adjustment changes an analyzer before it runs.
type adjustment func(analyzer *analyze.Analyzer) *analyze.Analyzer

// withoutOwnership runs the analysis without ownership, to show what a proof
// owes to it.
func withoutOwnership(analyzer *analyze.Analyzer) *analyze.Analyzer {
	return analyzer.WithoutOwnership()
}

// mainModule is the file of the only module of a test.
const mainModule = "main.ts"

// itemName is the name of the object type in most programs.
const itemName = "Item"

// analyzeModule analyses a module whose whole text is given, after the
// adjustments.
func analyzeModule(test *testing.T, module string, solver *smt.Solver, adjustments ...adjustment) *analyze.Result {
	test.Helper()

	return analyzeModules(test, []moduleFile{{name: mainModule, text: module}}, solver, adjustments...)
}

// moduleFile is a file in the source folder of a virtual project.
type moduleFile struct {
	name string
	text string
}

// virtualFolder is a file system with one more folder: a module is imported
// only from a folder that exists, and an overlay adds files alone.
type virtualFolder struct {
	vfs.FS

	path string
}

// DirectoryExists reports whether a folder exists.
func (folder virtualFolder) DirectoryExists(path tspath.RootedDirectoryPath) bool {
	return string(path) == folder.path || folder.FS.DirectoryExists(path)
}

// parsedFiles shares the parsed declaration files of the library among the
// programs that are open side by side: loading and checking them again for each
// program was most of the work of a test (docs/performance.md). The plugin
// changes no syntax tree, and the cache compares the text of a file.
//
//nolint:gochecknoglobals // the tests of the package share it on purpose
var parsedFiles = shimcompiler.NewParsedFileCache()

// analyzeModules analyses the modules of a virtual project, listed in its
// configuration in the order given.
func analyzeModules(
	test *testing.T, modules []moduleFile, solver *smt.Solver, adjustments ...adjustment,
) *analyze.Result {
	test.Helper()

	return analyzeModulesAs(test, commonJavaScriptModules, modules, solver, adjustments...)
}

// commonJavaScriptModules says that the modules of the virtual project are of CommonJS.
const commonJavaScriptModules = `"module":"commonjs"`

// analyzeModulesAs is analyzeModules with the options of the compiler
// that say which modules it reads and makes.
func analyzeModulesAs(
	test *testing.T, moduleOptions string, modules []moduleFile, solver *smt.Solver, adjustments ...adjustment,
) *analyze.Result {
	test.Helper()

	names := make([]string, settings.EmptyLength, len(modules))

	directory := filepath.Join(testenvironment.RepositoryRoot(), "tests", "go-virtual-project")
	source := filepath.Join(directory, "src")
	overlay := driver.NewOverlayFS(virtualFolder{FS: driver.DefaultFS(), path: filepath.ToSlash(source)})

	for _, module := range modules {
		overlay.Set(filepath.Join(source, module.name), module.text)
		names = append(names, `"src/`+module.name+`"`)
	}

	overlay.Set(
		filepath.Join(directory, settings.ConfigurationFile),
		`{"compilerOptions":{"strict":true,"skipDefaultLibCheck":true,"target":"ES2022","lib":["ESNext","DOM"],`+
			moduleOptions+`,"jsx":"preserve","rootDir":"src"},`+
			`"files":[`+strings.Join(names, ",")+`]}`,
	)

	var options driver.LoadProgramOptions

	options.FS = overlay
	options.ParsedFiles = parsedFiles

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory,
		filepath.Join(directory, settings.ConfigurationFile),
		options,
	)
	if loadError != nil {
		test.Fatal(loadError)
	}

	// The program is closed when this function returns, not in a cleanup of
	// the test: the testing package keeps a cleanup function in the backing
	// array of the test's cleanup list after running it, and keeps every
	// parallel test in the list of its parent until the whole package is done,
	// so a cleanup that captured the program kept every program of the
	// package reachable, up to a peak of 2.6 GB (docs/performance.md).
	defer closeProgram(test, program)

	if len(parseDiagnostics) > settings.EmptyLength {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	for _, typeScriptDiagnostic := range program.Diagnostics() {
		test.Fatalf("TypeScript error in the test source: %s", typeScriptDiagnostic.Message)
	}

	analyzer := analyze.New(program, directory, configuration.Defaults(), solver)
	for _, adjust := range adjustments {
		analyzer = adjust(analyzer)
	}

	return analyzer.Run()
}

// closeProgram releases a program loaded for a test.
func closeProgram(test *testing.T, program *driver.Program) {
	test.Helper()

	closeError := program.Close()
	if closeError != nil {
		test.Error(closeError)
	}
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

// TestExhaustedResourceLimitIsUnproven verifies that an obligation z3 cannot
// decide within the resource limit is CP200 with the reason and a suggestion
// that asks for no setting: the limit is a constant of the plugin source
// (settings.ResourceLimit), and no option of a project changes it.
func TestExhaustedResourceLimitIsUnproven(test *testing.T) {
	test.Parallel()

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ExhaustedResourceLimit}
	result := analyzeWithSolver(test, `
export function twiceTheRest(total: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return (total % 3) * 2;
}
`, solver)

	messages := make([]string, settings.EmptyLength, len(result.Diagnostics))
	for _, reported := range result.Diagnostics {
		messages = append(messages, reported.Message)
	}

	expectMessages(test, messages, "reason:      z3 answered unknown: resource limit (rlimit) exhausted\n"+
		"  suggestion:  simplify the expression or split it into smaller functions with contracts")
}

// TestGenericCallPropagatesTheArgument verifies that identity(amount)
// carries the facts of amount, and that the result is still the same value:
// identity(amount) - 1 is disproved.
func TestGenericCallPropagatesTheArgument(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function identity<Type>(value: Type): Type { return value; }
export function proven(amount: PositiveOrZeroNumber): PositiveOrZeroNumber { return identity(amount); }
export function wrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber { return identity(amount) - 1; }
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")
}

// TestGenericCallWithCallbackIsNotPropagated verifies that a type parameter
// that also flows through a callback gives no facts (never a false proof).
func TestGenericCallWithCallbackIsNotPropagated(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function apply<Type>(value: Type, change: (input: Type) => Type): Type { return change(value); }
export function changed(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return apply(amount, (input: number): number => input - 5);
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value of changed")
}

// TestArrayLiteralElementsAreTheListedValues verifies the element facts of an
// array literal and that an index beyond its length is not trusted.
func TestArrayLiteralElementsAreTheListedValues(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function inBounds(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [first, second]; return amounts[1];
}
export function outOfBounds(first: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [first]; return amounts[1];
}
`)
	expectMessages(test, messages, "amounts[1] (index not proven in bounds)")
}

// TestArrayFactsAreLostWhenTheArrayCanChange verifies that an array literal
// stored in a binding mentioned anywhere it could change (a method call, an
// alias, a let) has no facts after a call or a write, and that a let read
// before any call, or after one that changes nothing, keeps them.
func TestArrayFactsAreLostWhenTheArrayCanChange(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function touch(): void {}
export function pushed(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount]; amounts.push(-1); return amounts[0];
}
export function aliased(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount]; const alias = amounts; alias[0] = -1; return amounts[0];
}
export function changedLet(amount: PositiveOrZeroNumber, change: () => void): PositiveOrZeroNumber {
  let amounts = [amount]; change(); return amounts[0];
}
export function letAfterHarmlessCall(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let amounts = [amount]; touch(); return amounts[0];
}
export function unchangedLet(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let amounts = [amount]; return amounts[0];
}
`)
	expectMessages(test, messages, "return value of pushed", "return value of aliased", "return value of changedLet")
}

// TestCopyKeepsTheLengthOfItsTime verifies that a copy of an array of objects
// has as many elements as the array had, whatever the array has later.
func TestCopyKeepsTheLengthOfItsTime(test *testing.T) {
	test.Parallel()

	for _, copied := range []string{
		"[...items]", "items.slice()", "items.filter((item: Item): boolean => true)",
		"items.map((item: Item): Item => item)",
		"items.toSorted((first: Item, second: Item): number => first.price - second.price)",
	} {
		messages := analyzeSource(test, `
interface Item { price: number }
export function use(items: Item[]): PositiveOrZeroNumber {
  const copy = `+copied+`; items.length = 0;
  if (items.length === 0) { for (const item of copy) { return -1; } }
  return 1;
}
`)
		expectMessages(test, messages, "return value of use")
	}
}

// TestMapCarriesTheCallbackContract verifies both directions of map: every
// element is proven against the callback's parameter contract, and every
// result element carries the callback's return contract.
func TestMapCarriesTheCallbackContract(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return value / 2; }
export function proven(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount];
  const halves = amounts.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => half(element));
  return halves[0];
}
export function wrongArgument(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount - 1];
  const copies = amounts.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => element);
  return amount;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: argument element of the map callback in wrongArgument")
}

// TestLetLosesTheFactOnReassignment verifies the state of a let through
// branches, reassignment and loops.
func TestLetLosesTheFactOnReassignment(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function merged(
  first: PositiveOrZeroNumber,
  second: PositiveOrZeroNumber,
  condition: boolean,
): PositiveOrZeroNumber {
  let result = first; if (condition) { result = second; } return result;
}
export function minus(amount: PositiveOrZeroNumber, condition: boolean): PositiveOrZeroNumber {
  let result = amount; if (condition) { result = amount - 1; } return result;
}
export function loop(amount: PositiveOrZeroNumber, limit: number): PositiveOrZeroNumber {
  let result = amount; while (result < limit) { result = result * 2; } return result;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of minus",
		// Twice zero is zero, so the loop never reaches a limit above it.
		"[CP100] Contract violated: end of the while loop in loop",
		"[CP100] Contract violated: return value of loop",
	)
}

// TestCallArgumentsAreProven verifies call-site obligations with guards.
func TestCallArgumentsAreProven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return value / 2; }
export function guarded(text: string): PositiveOrZeroNumber {
  const parsed = Number(text); return parsed >= 0 && parsed < Infinity ? half(parsed) : 0;
}
export function unguarded(text: string): PositiveOrZeroNumber { return half(Number(text)); }
export function negative(): PositiveOrZeroNumber { return half(-2); }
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
export function scanned(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let stored = amount;
  const amounts = [amount];
  const others = [amount];
  const set = (): void => { stored = -1; };
  set();
  for (const element of amounts) { if (element > 1) { return element; } }
  return amounts.length > 0 && others[0] > 5 ? others[0] : stored;
}
`)
	// stored is volatile, so the last return is not proven; amounts and
	// others stay tracked.
	expectMessages(test, messages, "stored (assigned in a nested function)")
}
