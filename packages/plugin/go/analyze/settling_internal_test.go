package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The files of the project of these tests. The library stands beside the
// source, and the analyzer takes it for the real one (warningsOfSource).
const (
	settlingSource  = "src/main.ts"
	settlingLibrary = "src/index.d.ts"
	// noLibrary is the text of a library that a test does not need.
	noLibrary = "export {};\n"
)

// writeProjectFile writes a file of a project and the directories above it.
func writeProjectFile(test *testing.T, name, text string) {
	test.Helper()

	directoryError := os.MkdirAll(filepath.Dir(name), settings.TestDirectoryMode)
	if directoryError != nil {
		test.Fatal(directoryError)
	}

	//nolint:gosec // the test writes only below its own temporary directory
	writeError := os.WriteFile(name, []byte(text), settings.TestFileMode)
	if writeError != nil {
		test.Fatal(writeError)
	}
}

// realTemporaryDirectory is a new temporary directory under its real path.
func realTemporaryDirectory(test *testing.T) string {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	return directory
}

// loadSettlingProject writes the project of a test into a directory and loads
// it. The caller closes the program.
func loadSettlingProject(test *testing.T, directory, source, library string) *driver.Program {
	test.Helper()

	configurationPath := filepath.Join(directory, "tsconfig.json")
	writeProjectFile(test, configurationPath, `{"compilerOptions":{"strict":true,"target":"ES2022","module":"es2022",`+
		`"moduleResolution":"bundler","lib":["ESNext"],"types":[]},"files":["src/main.ts","src/index.d.ts"]}`)
	writeProjectFile(test, filepath.Join(directory, settlingSource), source)
	writeProjectFile(test, filepath.Join(directory, settlingLibrary), library)

	var options driver.LoadProgramOptions

	program, _, loadError := driver.LoadProgram(directory, configurationPath, options)
	if loadError != nil {
		test.Fatal(loadError)
	}

	return program
}

// fileOf is the file of a program whose name ends with ending.
func fileOf(test *testing.T, program *driver.Program, ending string) *shimast.SourceFile {
	test.Helper()

	for _, file := range program.TSProgram.SourceFiles() {
		if strings.HasSuffix(string(file.FileName()), ending) {
			return file
		}
	}

	test.Fatalf("the program has no file %s", ending)

	return nil
}

// warningsOfSource returns the first line of each warning of an await in a
// module, which can import the declarations of a library from "./index".
func warningsOfSource(test *testing.T, source, library string) []string {
	test.Helper()

	directory := realTemporaryDirectory(test)
	program := loadSettlingProject(test, directory, source, library)

	defer func() {
		closeError := program.Close()
		if closeError != nil {
			test.Error(closeError)
		}
	}()

	for _, typeScriptDiagnostic := range program.Diagnostics() {
		test.Fatalf("TypeScript error in the test source: %s", typeScriptDiagnostic.Message)
	}

	analyzer := New(program, directory, configuration.Defaults(), nil)
	// The digest of the library decides that a file is one of it.
	analyzer.libraryFiles[fileOf(test, program, settlingLibrary)] = true
	analyzer.warnAwaits(fileOf(test, program, settlingSource))

	return headlines(test, analyzer.diagnostics)
}

// headlines returns the first line of each diagnostic, and fails for one that
// is not the warning CP201.
func headlines(test *testing.T, diagnostics []driver.Diagnostic) []string {
	test.Helper()

	lines := make([]string, settings.EmptyLength, len(diagnostics))

	for _, reported := range diagnostics {
		if reported.IsError() || reported.Code != int32(diagnostic.UnsettledPromise) {
			test.Errorf("want a warning CP201, got severity %d of code %d", reported.Severity, reported.Code)
		}

		headline, _, _ := strings.Cut(reported.Message, newline)
		lines = append(lines, headline)
	}

	return lines
}

// expectWarnings fails unless the first lines of the warnings are the expected
// ones, in this order.
func expectWarnings(test *testing.T, warnings, expected []string) {
	test.Helper()

	if !slices.Equal(warnings, expected) {
		test.Errorf("got\n%s\nwant\n%s", strings.Join(warnings, newline), strings.Join(expected, newline))
	}
}

// warningIn is the first line of the warning of an await in a function.
func warningIn(function string) string {
	return waitingIn(function, "await")
}

// waitingIn is the first line of the warning of a place in a function that
// waits: an await, or a yield or a return of an async generator.
func waitingIn(function, place string) string {
	return "[CP201] Not proven that " + function + " goes on after this " + place + "."
}

// TestEveryAwaitIsWarned verifies that each form that waits gives one warning
// with the function whose code it is: an await in a nested function, in a
// computed name (code of the function around it) and at the top level of a
// module, a for await, an await using in a statement and in the head of a loop,
// both forms in one head, and an await in an await. A using without await, a
// for...of and a Promise that nobody awaits give none.
func TestEveryAwaitIsWarned(test *testing.T) {
	test.Parallel()

	warnings := warningsOfSource(test, `
declare const waiting: Promise<string>;
declare const nested: Promise<string>[];
declare const locks: AsyncDisposable[];
declare const lock: Disposable;
export async function outer(): Promise<void> {
  const inner = async (): Promise<string> => await waiting;
  const named = { async [await waiting](): Promise<void> { await inner(); } };
  void named;
}
export async function rounds(): Promise<void> {
  for await (const text of nested) { void text; }
  for (await using held of locks) { void held; }
  for await (await using held of locks) { void held; }
  await using first = locks[0], second = locks[1];
  await nested[Number(await waiting)];
}
export function without(): void {
  using held = lock;
  for (const one of nested) { void one; }
  void waiting;
}
export const text: string = await waiting;
`, noLibrary)

	inRounds := warningIn("rounds")

	expected := []string{
		warningIn("inner"), warningIn("outer"), warningIn("(anonymous function)"),
		inRounds, inRounds, inRounds, inRounds, inRounds, inRounds, inRounds,
		warningIn(moduleTopLevel),
	}
	expectWarnings(test, warnings, expected)
}

// TestAsyncGeneratorWaitsAreWarned verifies that a yield and a return of an
// async generator give a warning when their value can be a Promise, because the
// generator awaits it there: also a Promise that an assertion calls a text, a
// value of the type void, which an async function can give, and an object, whose
// type can hide the method then. A yield* waits for each Promise of the other
// generator. An await in the operand has its own warning, and what it gives is
// never a Promise.
func TestAsyncGeneratorWaitsAreWarned(test *testing.T) {
	test.Parallel()

	warnings := warningsOfSource(test, `
declare const waiting: Promise<string>;
declare const unknown: unknown;
declare const hidden: { readonly name: string };
declare const nothing: () => void;
declare const either: string | Promise<string>;
declare const nested: AsyncGenerator<string>;
export async function* yields(): AsyncGenerator<unknown> {
  yield waiting;
  yield (waiting as unknown as string);
  yield unknown;
  yield hidden;
  yield nothing();
  yield either;
  yield { ...hidden };
  yield { then(resolve: (value: number) => void): void { resolve(1); } };
}
export async function* delegates(): AsyncGenerator<unknown> {
  yield* nested;
  yield* [waiting];
}
export async function* returns(): AsyncGenerator<string, string> {
  try { return waiting; } finally { void 0; }
}
export async function* awaits(): AsyncGenerator<unknown> {
  yield await waiting;
}
export class Shop {
  async *prices(): AsyncGenerator<unknown> { yield waiting; }
}
`, noLibrary)

	inYields := waitingIn("yields", "yield")

	expected := []string{
		inYields, inYields, inYields, inYields, inYields, inYields, inYields, inYields,
		waitingIn("delegates", "yield*"), waitingIn("delegates", "yield*"),
		waitingIn("returns", "return"),
		waitingIn("awaits", "await"),
		waitingIn("Shop.prices", "yield"),
	}
	expectWarnings(test, warnings, expected)
}

// TestValuesThatAreNoPromiseAreNotWarned verifies that no warning stands where
// nothing waits: a yield and a return of an async generator with a value that is
// never an object, that is written there as an object or a list, or without a
// value, and those of the functions that do not await them, also inside of an
// async generator.
func TestValuesThatAreNoPromiseAreNotWarned(test *testing.T) {
	test.Parallel()

	warnings := warningsOfSource(test, `
declare const waiting: Promise<string>;
declare const branded: string & { readonly brand: "name" };
export async function* values(count: number, text: string | undefined): AsyncGenerator<unknown, unknown> {
  yield 1;
  yield branded;
  yield { name: text, nested: { waiting } };
  yield [waiting];
  yield count > 1;
  yield text;
  yield;
  yield null;
  if (count > 2) { return; }
  const inner = async (): Promise<string> => { return waiting; };
  const each = function* (): Generator<Promise<string>, Promise<string>> { yield waiting; return waiting; };
  void inner;
  void each;
  return count;
}
export async function returned(): Promise<string> { return waiting; }
export function* synchronous(): Generator<Promise<string>> { yield waiting; yield* [waiting]; }
`, noLibrary)

	expectWarnings(test, warnings, []string{})
}

// foreverLibrary declares runForever as the library does.
const foreverLibrary = "export declare function runForever(round: () => Promise<void>): Promise<never>;\n"

// TestRunForeverOfTheLibraryIsNotWarned verifies that an await of runForever
// of the library gives no warning, also under another name, from an import of
// the whole module and in parentheses, while the await in its round does, and so does a round that
// gives a Promise which nobody is known to settle: the next round would never begin.
func TestRunForeverOfTheLibraryIsNotWarned(test *testing.T) {
	test.Parallel()

	warnings := warningsOfSource(test, `
import { runForever, runForever as serve } from "./index";
import * as library from "./index";
declare const waiting: Promise<void>;
export async function named(): Promise<void> { await runForever(async (): Promise<void> => { await waiting; }); }
export async function renamedTerms(): Promise<void> { await serve((): Promise<void> => waiting); }
export async function whole(): Promise<void> { await (library.runForever((): Promise<void> => waiting)); }
`, foreverLibrary)

	round := "[CP201] Not proven that (anonymous function) goes on after this round."
	expected := []string{warningIn("(anonymous function)"), round, round}
	expectWarnings(test, warnings, expected)
}

// TestOtherRunForeverIsWarned verifies that the name alone does not silence the
// warning: a function of the project, a declaration the project adds to the
// module of the library, an object whose type is or is claimed to be the
// library, a function taken from such an object, an object that holds the
// function, and another function of the library.
func TestOtherRunForeverIsWarned(test *testing.T) {
	test.Parallel()

	sources := map[string]string{
		"own": `
async function runForever(): Promise<void> {}
export async function own(): Promise<void> { await runForever(); }
`,
		"added": `
import { runForever } from "./index";
declare module "./index" { export function runForever(count: number): Promise<never>; }
export async function added(): Promise<void> { await runForever(1); }
`,
		"claimed": `
import type * as library from "./index";
const claim = {} as typeof library;
export async function claimed(): Promise<void> { await claim.runForever((): Promise<void> => Promise.resolve()); }
`,
		"typed": `
const fake: typeof import("./index") = {
	runForever: (): Promise<never> => new Promise<never>((): void => {}),
	settle: (): Promise<void> => new Promise<void>((): void => {}),
};
export async function typed(): Promise<void> { await fake.runForever((): Promise<void> => Promise.resolve()); }
`,
		"taken": `
const typed = {} as typeof import("./index");
const { runForever } = typed;
export async function taken(): Promise<void> { await runForever((): Promise<void> => Promise.resolve()); }
`,
		"held": `
import { runForever } from "./index";
const copy = { runForever };
export async function held(): Promise<void> { await copy.runForever((): Promise<void> => Promise.resolve()); }
`,
		"other": `
import { settle } from "./index";
export async function other(): Promise<void> { await settle(); }
`,
	}
	for function, source := range sources {
		warnings := warningsOfSource(test, source, foreverLibrary+"export declare function settle(): Promise<void>;\n")

		if expected := []string{warningIn(function)}; !slices.Equal(warnings, expected) {
			test.Errorf("%s: got\n%s", function, strings.Join(warnings, newline))
		}
	}
}
