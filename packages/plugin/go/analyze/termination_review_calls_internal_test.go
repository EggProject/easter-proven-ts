package analyze_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// operation is one way of the language to run a member without knowing its object.
type operation struct {
	name string
	// member is the member of a class, with BODY where its code stands, and stated is how an
	// interface states it.
	member, stated string
	// use runs the member of the value.
	use string
}

func operations() []operation {
	return []operation{
		{
			name:   "a call",
			member: `run(): number { BODY return 1; }`,
			stated: `run(): number`,
			use:    `object.run();`,
		},
		{
			name:   "a read",
			member: `get run(): number { BODY return 1; }`,
			stated: `readonly run: number`,
			use:    `void object.run;`,
		},
		{
			name:   "a write",
			member: `set run(value: number) { BODY }`,
			stated: `run: number`,
			use:    `object.run = 1;`,
		},
		{
			name:   "a template",
			member: `toString(): string { BODY return ""; }`,
			stated: `toString(): string`,
			use:    "void `${object}`;",
		},
		{
			name:   "a sum",
			member: `valueOf(): number { BODY return 1; }`,
			stated: `valueOf(): number`,
			use:    `void (Number(object) + 1);`,
		},
		{
			name:   "a conversion to a primitive value",
			member: `[Symbol.toPrimitive](): string { BODY return ""; }`,
			stated: `[Symbol.toPrimitive](): string`,
			use:    `void ("" + String(object));`,
		},
		{
			name:   "the name of an object",
			member: `get [Symbol.toStringTag](): string { BODY return ""; }`,
			stated: `readonly [Symbol.toStringTag]: string`,
			use:    "void `${object}`;",
		},
	}
}

// protocolOperations run a member that a protocol of the language names.
func protocolOperations() []operation {
	return []operation{
		{
			name:   "a loop over elements",
			member: `*[Symbol.iterator](): Generator<number, void> { BODY yield 1; }`,
			stated: `[Symbol.iterator](): Generator<number, void>`,
			use:    `for (const one of object) { void one; }`,
		},
		{
			name:   "a spread into a list",
			member: `*[Symbol.iterator](): Generator<number, void> { BODY yield 1; }`,
			stated: `[Symbol.iterator](): Generator<number, void>`,
			use:    `void [...object];`,
		},
		{
			name:   "a using declaration",
			member: `[Symbol.dispose](): void { BODY }`,
			stated: `[Symbol.dispose](): void`,
			use:    `{ using held = object; void held; }`,
		},
		{
			name:   "instanceof",
			member: `[Symbol.hasInstance](value: unknown): boolean { BODY return value === 1; }`,
			stated: `[Symbol.hasInstance](value: unknown): boolean`,
			use:    `void ({} instanceof (object as unknown as new () => object));`,
		},
		{
			name:   "a conversion to JSON",
			member: `toJSON(): number { BODY return 1; }`,
			stated: `toJSON(): number`,
			use:    `void JSON.stringify(object);`,
		},
		{
			name:   "a comparison",
			member: `valueOf(): number { BODY return 1; }`,
			stated: `valueOf(): number`,
			use:    `void (Number(object) < 2);`,
		},
		{
			name:   "the key of delete",
			member: `toString(): string { BODY return "a"; }`,
			stated: `toString(): string`,
			use:    `delete ({ a: 1 } as Record<string, number>)[object as unknown as string];`,
		},
	}
}

// holder is a place that gives the object of the member. It has MEMBER, STATED and USE.
type holder struct {
	name, text, body string
}

// holders give an object that can be the one whose member runs.
func holders() []holder {
	const throughField = "if (this.other !== undefined) { const object: Item = this.other; USE }"

	return []holder{
		{
			name: "a public field", body: throughField,
			text: "export class Item { other: Item | undefined; MEMBER }\n",
		},
		{
			name: "a parameter that is a field", body: throughField,
			text: "export class Item { constructor(readonly other: Item | undefined) {} MEMBER }\n",
		},
		{
			name: "an interface", body: "const object: Shape = this.other; USE",
			text: "interface Shape { STATED }\n" +
				"export class Item { constructor(private readonly other: Shape) {} MEMBER }\n",
		},
		{
			name: "a constant of the file", body: "const object: Item = shared; USE",
			text: "class Item { MEMBER }\nconst shared: Item = new Item();\n" +
				"export function use(): void { const object: Item = shared; USE }\n",
		},
	}
}

// fill writes the program of an operation and a holder.
func (current *operation) fill(place *holder) string {
	member := strings.ReplaceAll(current.member, "BODY", place.body)
	text := strings.NewReplacer("MEMBER", member, "STATED", current.stated).Replace(place.text)

	return strings.ReplaceAll(text, "USE", current.use)
}

// TestEveryOperationRunsItsMember verifies that a member that leads back to itself through an
// operation of the language is reported, wherever its object comes from, and that the same
// operation on an object of a class without such a way is accepted.
func TestEveryOperationRunsItsMember(test *testing.T) {
	test.Parallel()

	for _, current := range slices.Concat(operations(), protocolOperations()) {
		for _, place := range holders() {
			test.Run(current.name+" of "+place.name, func(test *testing.T) {
				test.Parallel()
				expectUndecided(test, current.fill(&place))
			})
		}

		test.Run(current.name+" of an object without a way back", func(test *testing.T) {
			test.Parallel()
			expectNoMessage(test, "class Leaf { "+strings.ReplaceAll(current.member, "BODY", "")+" }\n"+
				"export function use(): void { const object: Leaf = new Leaf(); "+current.use+" }\n")
		})
	}
}

func expectUndecided(test *testing.T, program string) {
	test.Helper()

	messages := joinLines(analyzeSource(test, program))
	if !strings.Contains(messages, "End not proven") && !strings.Contains(messages, "Endless recursion") {
		test.Errorf("no message about the end of\n%s\n%s", program, messages)
	}
}

func expectNoMessage(test *testing.T, program string) {
	test.Helper()

	if messages := analyzeSource(test, program); len(messages) > settings.EmptyLength {
		test.Errorf("a correct program is refused\n%s\n%s", program, joinLines(messages))
	}
}

// endlessPrograms run a function of their own again and again.
func endlessPrograms() map[string]string {
	return map[string]string{
		"a write through a namespace": `namespace Registry { export let action: () => void = (): void => {};
  export function run(): void { action(); } }
Registry.action = (): void => { Registry.run(); };
Registry.run();
export {};
`,
		"a setter behind a constant": `class Step { run: () => number = (): number => 0; }
class Long extends Step {}
const short: Step = new Step();
let step: Step = new Long();
let first: Step = short;
let second: Step = first;
let third: Step = second;
step = third;
step.run = start;
export function start(): number { return short.run(); }
`,
		"super in an object literal": `const base: { run(): number } = { run(): number { return start(); } };
const own: { run(): number } = { __proto__: base,
  run(): number { return super.run(); } } as { run(): number };
export function start(): number { return own.run(); }
`,
		"throw of a generator": `class Again extends Error { public again: () => void;
  public constructor(again: () => void) { super("a"); this.again = again; } }
function* take(): Generator<number, void> { try { yield 1; }
  catch (error) { if (error instanceof Again) { error.again(); } } }
export function run(): void { const steps: Generator<number, void> = take();
  steps.next(); steps.throw(new Again(run)); }
`,
		"a rejected Promise": `class Again extends Error { public again: () => Promise<void>;
  public constructor(again: () => Promise<void>) { super("a"); this.again = again; } }
export async function run(): Promise<void> {
  try { await Promise.reject(new Again(run)); } catch (error) { if (error instanceof Again) { await error.again(); } }
}
`,
	}
}

// TestCallsOfOneFile verifies programs that only stand alone: beside others their objects get
// further messages about sharing.
func TestCallsOfOneFile(test *testing.T) {
	test.Parallel()

	for name, program := range endlessPrograms() {
		test.Run("wrong "+name, func(test *testing.T) {
			test.Parallel()
			expectUndecided(test, program)
		})
	}

	for name, program := range map[string]string{
		"super in an object literal": `const base: { run(): number } = { run(): number { return 1; } };
const own: { run(): number } = { __proto__: base,
  run(): number { return super.run(); } } as { run(): number };
export function start(): number { return own.run(); }
`,
		"super with a label": `const base: { go(): string } = { go(): string { return "a"; } };
const child: { go(): string } = { __proto__: base, go(): string { return super.go(); } } as { go(): string };
export function show(): string { return child.go(); }
`,
	} {
		test.Run("correct "+name, func(test *testing.T) {
			test.Parallel()
			expectNoMessage(test, program)
		})
	}
}
