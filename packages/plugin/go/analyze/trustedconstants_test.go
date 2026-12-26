package analyze_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// constantPlace is a place of a function where a constant of the module can be
// changed: CHANGE is the change, and _N makes a name of its own.
type constantPlace struct {
	name   string
	source string
}

func constantPlaces() []constantPlace {
	return slices.Concat(statementPlaces(), functionPlaces())
}

// statementPlaces are the places in the statements of a function.
func statementPlaces() []constantPlace {
	return []constantPlace{
		{name: "statement", source: `function change_N(): void { CHANGE; }`},
		{name: "return", source: `function change_N(): number { return CHANGE; }`},
		{name: "variable", source: `function change_N(): number { const x: number = CHANGE; return x; }`},
		{name: "if condition", source: `function change_N(): void { if (CHANGE > 3) { id(1); } }`},
		{name: "if branch", source: `function change_N(): void { if (id(1) === 1) { CHANGE; } }`},
		{name: "else branch", source: `function change_N(): void { if (id(1) === 1) { id(1); } else { CHANGE; } }`},
		{name: "argument", source: `function change_N(): void { id(CHANGE); }`},
		{name: "nested argument", source: `function change_N(): void { id(id(CHANGE)); }`},
		{name: "try", source: `function change_N(): void { try { CHANGE; } finally { id(1); } }`},
		{name: "catch", source: `function change_N(): void { try { id(1); throw new Error(""); } catch { CHANGE; } }`},
		{name: "finally", source: `function change_N(): void { try { id(1); } finally { CHANGE; } }`},
		{name: "try throw", source: `
function change_N(): void { try { CHANGE; throw new Error(""); } catch { id(1); } }`},
		{name: "void", source: `function change_N(): void { void CHANGE; }`},
		{name: "binary right", source: `function change_N(): number { return id(1) + CHANGE; }`},
		{name: "binary left", source: `function change_N(): number { return CHANGE + id(1); }`},
		{name: "and", source: `function change_N(): number { return id(1) && CHANGE; }`},
		{name: "or", source: `function change_N(): number { return id(0) || CHANGE; }`},
		{name: "nullish", source: `function pick_N(): number | null { return null; }
function change_N(): number { return pick_N() ?? CHANGE; }`},
		{name: "comma", source: `function change_N(): number { return (id(1), CHANGE); }`},
		{name: "comma left", source: `function change_N(): number { return (CHANGE, id(1)); }`},
		{name: "assign", source: `function change_N(): number { let x = 0; x = CHANGE; return x; }`},
		{name: "compound", source: `function change_N(): number { let x = 0; x += CHANGE; return x; }`},
		{name: "logical assign", source: `function change_N(): number { let x = 0; x ||= CHANGE; return x; }`},
		{name: "field target", source: `
function change_N(): number { const x = { a: 0 }; x.a = CHANGE; return x.a; }`},
		{name: "conditional", source: `function change_N(): number { return id(1) === 1 ? CHANGE : 0; }`},
		{name: "conditional test", source: `function change_N(): number { return CHANGE ? 1 : 0; }`},
		{name: "minus sign", source: `function change_N(): number { return -CHANGE; }`},
		{name: "not", source: `function change_N(): boolean { return !CHANGE; }`},
		{name: "await", source: `async function run_N(): Promise<number> { return await CHANGE; }
function change_N(): void { void run_N(); }`},
		{name: "while body", source: `function change_N(): void { let x = 0; while (x < 1) { x += 1; CHANGE; } }`},
		{name: "for body", source: `function change_N(): void { for (let x = 0; x < 1; x++) { CHANGE; } }`},
		{name: "for of body", source: `function change_N(): void { for (const x of [1]) { CHANGE; id(x); } }`},
		{name: "for in body", source: `
function change_N(): void { for (const x in { a: 1 }) { CHANGE; id(x.length); } }`},
		{name: "do body", source: `function change_N(): void { let x = 0; do { x += 1; CHANGE; } while (x < 1); }`},
	}
}

// functionPlaces are the kinds of functions the change can stand in.
func functionPlaces() []constantPlace {
	return []constantPlace{
		{name: "arrow", source: `const change_N = (): number => CHANGE;`},
		{name: "arrow block", source: `const change_N = (): void => { CHANGE; };`},
		{name: "function expression", source: `const change_N = function (): void { CHANGE; };`},
		{name: "nested arrow", source: `function change_N(): void { const run_N = (): number => CHANGE; run_N(); }`},
		{name: "callback", source: `function change_N(): void { [1].forEach((): void => { CHANGE; }); }`},
		{name: "method", source: `class Box_N { run(): void { CHANGE; } }
function change_N(): void { new Box_N().run(); }`},
		{name: "static method", source: `class Box_N { static run(): void { CHANGE; } }
function change_N(): void { Box_N.run(); }`},
		{name: "constructor", source: `class Box_N { constructor() { CHANGE; } }
function change_N(): void { new Box_N(); }`},
		{name: getterForm, source: `class Box_N { get run(): number { return CHANGE; } }
function change_N(): void { id(new Box_N().run); }`},
		{name: "setter", source: `class Box_N { set run(value: number) { CHANGE; } }
function change_N(): void { new Box_N().run = 1; }`},
		{name: "literal method", source: `const box_N = { run(): void { CHANGE; } };
function change_N(): void { box_N.run(); }`},
		{name: "literal getter", source: `const box_N = { get run(): number { return CHANGE; } };
function change_N(): void { id(box_N.run); }`},
		{name: "generator", source: `function* run_N(): Generator<number> { yield 1; CHANGE; }
function change_N(): void { for (const x of run_N()) { id(x); } }`},
		{name: "generator before", source: `function* run_N(): Generator<number> { CHANGE; yield 1; }
function change_N(): void { for (const x of run_N()) { id(x); } }`},
		{name: "async", source: `async function run_N(): Promise<void> { await Promise.resolve(1); CHANGE; }
function change_N(): void { void run_N(); }`},
		{name: "unreachable after return", source: `
function change_N(): void { if (id(1) === 1) { CHANGE; return; } id(1); }`},
		{name: "private method", source: `class Box_N { #run(): void { CHANGE; } go(): void { this.#run(); } }
function change_N(): void { new Box_N().go(); }`},
		{name: "overload", source: `function run_N(value: number): void;
function run_N(value: string): void;
function run_N(value: number | string): void { CHANGE; id(value === 1 ? 1 : 2); }
function change_N(): void { run_N(1); }`},
		{name: "namespace", source: `namespace Inner_N { export function run_N(): void { CHANGE; } }
function change_N(): void { Inner_N.run_N(); }`},
		{name: "async arrow", source: `const run_N = async (): Promise<number> => { return CHANGE; };
function change_N(): void { void run_N(); }`},
	}
}

// constantChanges is a module where each place changes a constant of its own.
func constantChanges(change string) string {
	var source strings.Builder

	source.WriteString(`
interface Item { price: PositiveOrZeroNumber }
function id(value: number): number { return value; }
`)

	for index, place := range constantPlaces() {
		text := "const shared_N: Item = { price: 5 };\n" + strings.ReplaceAll(place.source, "CHANGE", change) +
			"\nexport function use_N(): PositiveOrZeroNumber { change_N(); return shared_N.price; }\n"
		source.WriteString(strings.ReplaceAll(text, "_N", strconv.Itoa(index)))
	}

	return source.String()
}

// TestChangeOfAConstantIsProvenWhereItIsTrusted verifies every place where a
// change of a constant leaves its declared type trusted: a wrong value is an
// error there, and with a right one everything is proven.
func TestChangeOfAConstantIsProvenWhereItIsTrusted(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, constantChanges("(shared_N.price = 1)")))

	messages := analyzeSource(test, constantChanges("(shared_N.price = -1)"))

	for index, place := range constantPlaces() {
		assigned := "value assigned to shared" + strconv.Itoa(index) + ".price"
		if !strings.Contains(strings.Join(messages, "\n"), assigned) {
			test.Errorf("%s: no diagnostic for the %s", place.name, assigned)
		}
	}
}

const (
	// sharedFile holds the constant, and holderFile a module that can name it.
	sharedFile = "src/shared.ts"
	holderFile = "src/holder.ts"
)

// constantModule holds a constant that other files name.
func constantModule() moduleFile {
	return moduleFile{name: "shared.ts", text: libraryImport + `
export interface Item { price: PositiveOrZeroNumber }
export interface Loose { price: number }
export const shared: Item = { price: 5 };
export function read(): PositiveOrZeroNumber { return shared.price; }
`}
}

// TestConstantIsHeldByAnotherFile verifies that a constant another file holds
// under a type without its condition is not trusted in its own file.
func TestConstantIsHeldByAnotherFile(test *testing.T) {
	test.Parallel()

	for name, holding := range map[string]string{
		"its name": `import { type Loose, shared } from "./shared";
const second: Loose = shared; export function change(): void { second.price = -1; }`,
		"another name": `import { type Loose, shared as other } from "./shared";
const second: Loose = other; export function change(): void { second.price = -1; }`,
		"the module": `import * as all from "./shared";
const second: all.Loose = all.shared; export function change(): void { second.price = -1; }`,
		"the module read by a pattern": `import * as all from "./shared";
const { shared: second }: { shared: all.Loose } = all;
export function change(): void { second.price = -1; }`,
		"a module loaded later": `import type { Loose } from "./shared";
export async function change(): Promise<void> {
  const all = await import("./shared"); const second: Loose = all.shared; second.price = -1;
}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := projectMessages(test, []moduleFile{constantModule(), {name: "holder.ts", text: holding}})
			if !strings.Contains(strings.Join(messages, "\n"), "Contract not proven for return value of read") {
				test.Errorf("the value of the constant is trusted, got %d diagnostics: %s", len(messages), messages)
			}
		})
	}
}

// TestConstantIsHeldByADeclaredModule verifies that a module with a declaration
// file, which can hold a constant of another one, ends the trust when it is
// taken as an object: one of the project, and a package that exports it.
func TestConstantIsHeldByADeclaredModule(test *testing.T) {
	test.Parallel()

	for specifier, holder := range map[string]moduleFile{
		"./outside": {name: "src/" + outsideModule, text: `export declare const shared: { price: number };`},
		"linked":    {name: "node_modules/linked/index.d.ts", text: `export { shared } from "../../src/shared";`},
	} {
		test.Run(specifier, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(analyzeProject(test, temporaryProject{
				files: map[string]string{
					sharedFile:  constantModule().text,
					holder.name: holder.text,
					holderFile: `import * as all from "` + specifier + `";
const held: { shared: { price: number } } = all; export function change(): void { held.shared.price = -1; }`,
				},
				links: nil, options: nil, roots: []string{sharedFile, holderFile}, exclude: nil,
			}), lineEnd)
			if !strings.Contains(messages, "Contract not proven for return value of read") {
				test.Errorf("the value of the constant is trusted: %s", messages)
			}
		})
	}
}

// TestConstantBesideAnAugmentedPackage verifies that a package that exports a
// type the project adds to holds no constant of the project.
func TestConstantBesideAnAugmentedPackage(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			sharedFile:                         constantModule().text,
			"node_modules/linked/index.d.ts":   `export { Options } from "./options";`,
			"node_modules/linked/options.d.ts": `export interface Options { size: number }`,
			holderFile: `import * as all from "linked";
declare module "linked/options" { interface Options { color: string } }
export type Colors = all.Options;`,
		},
		links: nil, options: nil, roots: []string{sharedFile, holderFile}, exclude: nil,
	}))
}

// TestConstantIsReadByAnotherFile verifies that a constant stays trusted when
// another file reads it, or changes it under its type.
func TestConstantIsReadByAnotherFile(test *testing.T) {
	test.Parallel()

	reader := moduleFile{name: "reader.ts", text: libraryImport + `
import { type Item, shared } from "./shared";
function reset(item: Item): void { item.price = 0; }
export function price(): PositiveOrZeroNumber { return shared.price; }
export function change(): void { shared.price = 1; reset(shared); }
`}
	expectMessages(test, projectMessages(test, []moduleFile{constantModule(), reader}))
}

// TestConstantIsChangedByAnotherFile verifies that a wrong value another file
// writes into a constant is found.
func TestConstantIsChangedByAnotherFile(test *testing.T) {
	test.Parallel()

	for name, change := range map[string]string{
		"a write":         "shared.price = -1;",
		"a call":          "lower(shared);",
		"an operator":     "shared.price -= 9;",
		"a library write": "Object.assign(shared, { price: -1 });",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := projectMessages(test, []moduleFile{constantModule(), {name: "writer.ts", text: `
import { type Loose, shared } from "./shared";
function lower(item: Loose): void { item.price = -1; }
export function change(): void { lower({ price: 1 }); ` + change + ` }
`}})
			if len(messages) == settings.EmptyLength {
				test.Error("want a diagnostic, got none")
			}
		})
	}
}

// TestTwoNamesOfOneConstant verifies that two imported names of a constant are
// one object: what was known through one ends with a change through the other.
func TestTwoNamesOfOneConstant(test *testing.T) {
	test.Parallel()

	messages := projectMessages(test, []moduleFile{constantModule(), {name: "both.ts", text: libraryImport + `
import { shared, shared as other } from "./shared";
export function use(): PositiveOrZeroNumber {
  if (shared.price < 3) { return 0; } other.price = 0; return shared.price - 3;
}
`}})
	if len(messages) == settings.EmptyLength {
		test.Error("want a diagnostic, got none")
	}
}
