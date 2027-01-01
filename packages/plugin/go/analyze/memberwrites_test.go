package analyze_test

import (
	"testing"
)

const (
	lowClass          = "class Low {}\n"
	raisingUnderAName = "const hidden: { readonly name: string } = Raising;\n"
	changingFunction  = "const hidden: { readonly name: string } = (): void => { current.price = 5; };\n"
	typedKinds        = "const kinds: { Low: new () => object } = { Low };\n"
	plainKinds        = "const kinds = { Low };\n"
	kindsOfSpace      = "namespace Kinds { export class Low {} }\n"
	calledKinds       = "const kinds = { low: (): void => {} };\n"
	otherKinds        = "const others = { low: (): void => {} };\n"
	callsLow          = "kinds.low();"
	putUnderAKey      = "function put(key: string): void { (kinds as any)[key] = hidden; }\nput(\"Low\");\n"
	defineUnderKey    = "function put(key: string): void { Object.defineProperty(kinds, key, { value: hidden }); }\n" +
		"put(\"Low\");\n"
	putIntoOthers    = "function put(key: string): void { (others as any)[key] = hidden; }\nput(\"low\");\n"
	changeIntoOthers = "const change = (): void => { current.price = 5; };\n" +
		"function put(key: string): void { (others as any)[key] = change; }\nput(\"low\");\n"
	classIntoSpace = "tool.assign(Kinds, { Low: Raising });\n"
	listOfNames    = "const names: Record<string, { readonly name: string }> = {};\n"
)

// openTwice are the messages about a class that is written into a member of an object under a
// name that is not known: neither the value nor its type is proven to fit there.
func openTwice(object string) []string {
	return []string{openWrite + object, openWrite + object, currentCanChange}
}

// TestWriteCountsByWhatItCanWrite verifies that the project replaces a class in a member
// where a call or an assignment can write one there, also when the type of the value or of
// the object does not show it.
func TestWriteCountsByWhatItCanWrite(test *testing.T) {
	test.Parallel()

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "an unknown name gets a hidden class", want: wrong, ends: nil, source: madeWhileRead(
			raisingClass+lowClass+typedKinds+raisingUnderAName+putUnderAKey, makesLowOfConstant)},
		{
			name: "a hidden class is defined", want: openTwice("kinds["), ends: nil,
			source: madeWhileRead(
				raisingClass+lowClass+typedKinds+raisingUnderAName+defineUnderKey, makesLowOfConstant),
		},
		{name: "an object without a written type", want: wrong, ends: nil, source: madeWhileRead(
			raisingClass+lowClass+plainKinds+raisingUnderAName+putUnderAKey, makesLowOfConstant)},
		{
			name: "a definition in an object without a written type", want: openTwice("kinds["), ends: nil,
			source: madeWhileRead(
				raisingClass+lowClass+plainKinds+raisingUnderAName+defineUnderKey, makesLowOfConstant),
		},
		{
			name: "a class of a namespace", want: wrong, ends: nil,
			source: madeWhileRead(raisingClass+kindsOfSpace+raisingUnderAName+
				"function put(key: string): void { (Kinds as any)[key] = hidden; }\nput(\"Low\");\n", makesLowOfKinds),
		},
		{
			name: "a namespace and a function of the library in brackets", want: wrong,
			ends: []string{"for (globalThis as any)[\"Object\"][\"assign\"]("},
			source: madeWhileRead(
				raisingClass+kindsOfSpace+"(globalThis as any)[\"Object\"][\"assign\"](Kinds, { Low: Raising });\n",
				makesLowOfKinds),
		},
		{name: "the class itself", want: wrong, ends: nil, source: madeWhileRead(raisingClass+lowClass+typedKinds+
			"function put(key: string): void { (kinds as any)[key] = Raising; }\nput(\"Low\");\n", makesLowOfConstant)},
		{name: "a hidden function", want: wrong, ends: nil, source: madeWhileRead(
			calledKinds+changingFunction+"(kinds as any)[\"low\".trim()] = hidden;\n",
			callsLow,
		)},
		{
			name: "a hidden function through a parameter", want: wrong, ends: nil,
			source: madeWhileRead(calledKinds+changingFunction+
				"function put(into: any, key: string, value: { readonly name: string }): void { into[key] = value; }\n"+
				"put(kinds, \"low\", hidden);\n", callsLow),
		},
	})
}

// TestCopyByAFunctionThatNobodySees verifies that a function called assign counts as
// Object.assign when the project does not show what it does: a namespace keeps its members
// after a call that gets it.
func TestCopyByAFunctionThatNobodySees(test *testing.T) {
	test.Parallel()

	const inBrackets = "(globalThis as any)[\"Object\"]"

	wrong, assigned := []string{currentCanChange}, []string{"for tool.assign("}
	raisingSpace := raisingClass + kindsOfSpace

	expectCases(test, []effectCase{
		{name: "a value of the type any", want: wrong, ends: assigned, source: madeWhileRead(
			raisingSpace+"const tool = "+inBrackets+";\n"+classIntoSpace, makesLowOfKinds)},
		{name: "a parameter of the type any", want: wrong, ends: nil, source: madeWhileRead(raisingSpace+
			"function copy(tool: any): void { "+classIntoSpace+" }\ncopy("+inBrackets+");\n", makesLowOfKinds)},
		{
			name: "a value of an interface", want: append(isUnfollowed(), wrong...), ends: assigned,
			source: madeWhileRead(raisingSpace+
				"interface Tool { assign(into: object, from: object): object }\nconst tool: Tool = "+inBrackets+";\n"+
				classIntoSpace, makesLowOfKinds),
		},
		{
			name: "a function that is only declared", want: wrong, ends: []string{"for assign("},
			source: madeWhileRead(raisingSpace+
				"declare function assign(into: object, from: object): object;\nassign(Kinds, { Low: Raising });\n",
				makesLowOfKinds),
		},
		{name: "a member that is only declared", want: wrong, ends: assigned, source: madeWhileRead(raisingSpace+
			"declare const tool: { assign(into: object, from: object): object };\n"+classIntoSpace, makesLowOfKinds)},
		{name: "a pattern", want: wrong, ends: []string{"for copy("}, source: madeWhileRead(raisingSpace+
			"const { assign: copy } = "+inBrackets+";\ncopy(Kinds, { Low: Raising });\n", makesLowOfKinds)},
		{
			name: "a constant as the name", want: wrong, ends: []string{"for (globalThis as any)[\"Object\"][word]("},
			source: madeWhileRead(raisingSpace+
				"const word = \"assign\";\n"+inBrackets+"[word](Kinds, { Low: Raising });\n", makesLowOfKinds),
		},
		{name: "a method assign of an interface", want: nil, ends: nil, source: madeWhileRead(raisingSpace+
			"export const kinds = { Low: Raising };\n"+
			"interface Desk { assign(task: { readonly id: number }): string }\n"+
			"export function go(desk: Desk, task: { readonly id: number }): void { desk.assign(task); }\n",
			makesLowOfKinds)},
		{
			name: "a text under the name of an object of the library", want: nil, ends: nil,
			source: madeWhileRead(raisingSpace+
				"const labels: Record<string, string> = {};\nexport const label = labels[\"Object\"];\n",
				makesLowOfKinds),
		},
	})
}

// TestGetterUnderANameThatIsNotKnown verifies that what a getter gives counts for the member,
// also when the name of the getter is not known.
func TestGetterUnderANameThatIsNotKnown(test *testing.T) {
	test.Parallel()

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "a getter of a function", want: wrong, ends: nil, source: madeWhileRead(calledKinds+
			"const change = (): void => { current.price = 5; };\n"+
			"Object.defineProperty(kinds, \"low\".trim(), { get: (): (() => void) => change });\n", callsLow)},
		{
			name: "a getter of a class", want: openTwice("Kinds["), ends: nil,
			source: madeWhileRead(raisingClass+kindsOfSpace+
				"Object.defineProperty(Kinds, \"Low\".trim(), { get: (): unknown => Raising });\n", makesLowOfKinds),
		},
		{name: "a function in another object", want: nil, ends: nil, source: madeWhileRead(calledKinds+otherKinds+
			"const change = (): void => { current.price = 5; };\n"+
			"Object.defineProperty(others, \"low\".trim(), { get: (): (() => void) => change });\n", callsLow)},
	})
}

// TestWriteThatCannotReachTheMember verifies that neither the name of a method nor a write
// into another object replaces a member.
func TestWriteThatCannotReachTheMember(test *testing.T) {
	test.Parallel()

	raisingKinds := raisingClass + kindsOfSpace + "export const kinds = { Low: Raising };\n"

	expectCases(test, []effectCase{
		{name: "a page is opened", want: nil, ends: nil, source: madeWhileRead(
			raisingKinds+"export function go(url: string): void { location.assign(url); }\n", makesLowOfKinds)},
		{name: "a method assign of the project", want: nil, ends: nil, source: madeWhileRead(raisingKinds+
			"class Desk { public assign(name: string): string { return name; } }\nnew Desk().assign(\"a\");\n",
			makesLowOfKinds)},
		{name: "a known name in another object", want: nil, ends: nil, source: madeWhileRead(raisingClass+kindsOfSpace+
			"const kinds: { Low?: new () => object } = {};\nkinds.Low = Raising;\n", makesLowOfKinds)},
		{
			name: "a list of names", want: nil, ends: nil,
			source: madeWhileRead(raisingClass+lowClass+typedKinds+listOfNames+
				"export function fill(key: string): void { names[key] = { name: key }; }\n", makesLowOfConstant),
		},
		{name: "a list of names from a parameter", want: nil, ends: nil, source: madeWhileRead(
			raisingClass+lowClass+typedKinds+listOfNames+
				"function fill(key: string, value: { readonly name: string }): void { names[key] = value; }\n"+
				"fill(\"a\", { name: \"a\" });\n", makesLowOfConstant)},
		{name: "a function in another object", want: nil, ends: nil, source: madeWhileRead(
			calledKinds+otherKinds+changingFunction+putIntoOthers, callsLow)},
	})
}

// TestObjectThatGetsMembersOfAnother verifies that a write into one object counts for
// another one that has its members: behind a deleted member stands the one of the prototype.
func TestObjectThatGetsMembersOfAnother(test *testing.T) {
	test.Parallel()

	const removes = "delete (kinds as any).low;\n"

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{
			name: "a prototype that the project sets", want: wrong, ends: nil,
			source: madeWhileRead(calledKinds+otherKinds+
				changingFunction+putIntoOthers+"Object.setPrototypeOf(kinds, others);\n"+removes, callsLow),
		},
		{
			name: "a prototype in the literal",
			want: wrong, ends: nil,
			source: madeWhileRead(otherKinds+changingFunction+putIntoOthers+
				"const kinds = { __proto__: others, low: (): void => {} };\n"+removes, callsLow),
		},
		{name: "a spread of the other object", want: wrong, ends: nil, source: madeWhileRead(
			otherKinds+changingFunction+putIntoOthers+"const kinds = { ...others };\n", callsLow)},
		{name: "a copy of its members", want: wrong, ends: nil, source: madeWhileRead(
			calledKinds+otherKinds+changingFunction+putIntoOthers+"Object.assign(kinds, others);\n", callsLow)},
		{
			name: "a prototype that Reflect.set writes", want: wrong, ends: nil,
			source: madeWhileRead(calledKinds+otherKinds+
				changeIntoOthers+"Reflect.set(kinds, \"__proto__\", others);\n"+removes, callsLow),
		},
		{name: "a member of a namespace that another one exports", want: wrong, ends: nil, source: madeWhileRead(
			"namespace others { export function low(): void {} }\n"+changeIntoOthers+
				"namespace kinds { export const other = 1; }\nnamespace kinds { export import low = others.low; }\n",
			callsLow)},
		{name: "a base class", want: wrong, ends: nil, source: madeWhileRead(raisingClass+raisingUnderAName+lowClass+
			"class Base { public static Low: new () => object = Low; }\n"+
			"class Kinds extends Base { public static override Low: new () => object = Low; }\n"+
			"function put(key: string): void { (Base as any)[key] = hidden; }\nput(\"Low\");\n"+
			"delete (Kinds as any).Low;\n", makesLowOfKinds)},
		{name: "a copy of a literal that hides a class", want: wrong, ends: nil, source: madeWhileRead(raisingClass+
			raisingUnderAName+lowClass+"const Kinds = { Low: Low };\n"+
			"function put(key: string): void { Object.assign(Kinds, { [key]: hidden }); }\nput(\"Low\");\n",
			makesLowOfKinds)},
		{name: "a copy of the literal into another object", want: nil, ends: nil, source: madeWhileRead(raisingClass+
			raisingUnderAName+lowClass+"const Kinds = { Low: Low };\nconst Others = { Lowest: Low };\n"+
			"function put(key: string): void { Object.assign(Others, { [key]: hidden }); }\nput(\"Low\");\n",
			makesLowOfKinds)},
	})
}

// TestDictionaryChangesNoOtherObject verifies that an ordinary write of an object under a name
// that is not known counts only for the objects that can get it, also when the project hides a
// function and copies members elsewhere.
func TestDictionaryChangesNoOtherObject(test *testing.T) {
	test.Parallel()

	const (
		goods      = "interface Goods { readonly id: string; readonly weight: number }\n"
		log        = "export function log(value: unknown): string { return typeof value; }\nlog(change);\n"
		dictionary = "const all: Record<string, Goods> = {};\n" +
			"export function keep(goods: Goods): void { all[goods.id] = goods; }\n"
		packs      = "export function pack(goods: Goods): object { return { [goods.id]: goods }; }\n"
		copies     = "const other = { size: 1 };\nObject.assign(other, { size: 2 });\n"
		desk       = "class Desk { public low(): void {} }\n"
		change     = "const change = (): void => { current.price = 5; };\n"
		callsDesk  = "new Desk().low();"
		inherits   = "export const child: object = Object.create({ size: 1 });\n"
		totals     = "export const totals: Record<string, number> = Object.fromEntries([[\"a\", 1]]);\n"
		hiddenKind = "const others: Record<string, { readonly name: string }> = {};\n" +
			"others[\"low\".trim()] = hidden;\n"
	)

	wrong, ordinary := []string{currentCanChange}, goods+change+log

	expectCases(test, []effectCase{
		{
			name: "a literal with a key", want: nil, ends: nil,
			source: madeWhileRead(ordinary+packs+calledKinds, callsLow),
		},
		{name: "a copy with one more key", want: nil, ends: nil, source: madeWhileRead(ordinary+desk+
			"interface State { readonly [id: string]: Goods }\n"+
			"export function add(state: State, goods: Goods): State { return { ...state, [goods.id]: goods }; }\n",
			callsDesk)},
		{name: "a dictionary and a copy elsewhere", want: nil, ends: nil, source: madeWhileRead(
			ordinary+dictionary+copies+kindsOfSpace, makesLowOfKinds)},
		{name: "a dictionary and a prototype elsewhere", want: nil, ends: nil, source: madeWhileRead(
			ordinary+dictionary+inherits+desk, callsDesk)},
		{name: "a dictionary beside a list", want: nil, ends: nil, source: madeWhileRead(
			ordinary+dictionary+copies+"const list: Goods[] = [];\n", "new Set(list);")},
		{name: "numbers of Object.fromEntries", want: nil, ends: nil, source: madeWhileRead(
			ordinary+inherits+totals+calledKinds, callsLow)},
		{name: "a literal that hides a function", want: wrong, ends: nil, source: madeWhileRead(changingFunction+
			"const kinds = { low: (): void => {}, [\"low\".trim()]: hidden };\n", callsLow)},
		{name: "a copy of the dictionary", want: wrong, ends: nil, source: madeWhileRead(
			changingFunction+hiddenKind+calledKinds+"Object.assign(kinds, others);\n", callsLow)},
		{
			name: "a copy of a copy", want: wrong, ends: nil,
			source: madeWhileRead(changingFunction+hiddenKind+calledKinds+
				"const between = { size: 1 };\nObject.assign(between, others);\nObject.assign(kinds, between);\n",
				callsLow),
		},
		{name: "a copy into the prototype of a class", want: wrong, ends: nil, source: madeWhileRead(
			changingFunction+hiddenKind+desk+"Object.assign(Desk.prototype, others);\n", callsDesk)},
		{
			name: "a copy with spread arguments", want: wrong, ends: nil,
			source: madeWhileRead(changingFunction+hiddenKind+
				calledKinds+"const both: [object, object] = [kinds, others];\nObject.assign(...both);\n", callsLow),
		},
		{
			name: "the dictionary as a prototype", want: wrong, ends: nil,
			source: madeWhileRead(changingFunction+hiddenKind+
				"const kinds: { low(): void } = Object.create(others);\n", callsLow),
		},
	})
}

// TestWriteIntoAnotherKnownObject verifies that a function stays in the object that the
// project writes it into, however the function is written there.
func TestWriteIntoAnotherKnownObject(test *testing.T) {
	test.Parallel()

	const (
		changes = "low\".trim(), { value(): void { current.price = 5; } });\n"
		keeper  = "class Keeper {\n  private kept: object = {};\n" +
			"  public low(item: object): void { this.kept = item; }\n}\nexport const keeper = new Keeper();\n"
	)

	expectCases(test, []effectCase{
		{name: "a method in a descriptor", want: nil, ends: nil, source: madeWhileRead(calledKinds+otherKinds+
			"Object.defineProperty(others, \""+changes, callsLow)},
		{
			name: "a method in a descriptor of the same object", want: []string{currentCanChange}, ends: nil,
			source: madeWhileRead(
				calledKinds+"Object.defineProperty(kinds, \""+changes, callsLow),
		},
		{
			name: "a method of the same name that keeps its argument", want: nil, ends: nil,
			source: madeWhileRead(calledKinds+
				"const others: any = { low: (): void => {} };\n"+changeIntoOthers+keeper, callsLow),
		},
	})
}

// TestMemberThatAnotherTypeShares verifies that a write into a class or a namespace counts for
// those that have its members, although TypeScript accepts neither type for the other.
func TestMemberThatAnotherTypeShares(test *testing.T) {
	test.Parallel()

	const (
		change  = "const change = (): void => { current.price = 5; };\n"
		classes = "class Base { public static low(): void {} }\nclass kinds extends Base {\n" +
			"  public constructor(public readonly size: number) { super(); }\n}\n"
		spaces = "namespace Others { export function low(): void {} export const first = 1; }\n" +
			"namespace kinds { export import low = Others.low; export const second = 1; }\n"
	)

	expectCases(test, []effectCase{
		{
			name: "a class with another constructor", want: []string{openWrite + "Base[", currentCanChange}, ends: nil,
			source: madeWhileRead(change+classes+
				"Object.defineProperty(Base, \"low\".trim(), { value: change });\n", callsLow),
		},
		{
			name: "a class behind an interface", want: []string{openWrite + "into[", currentCanChange}, ends: nil,
			source: madeWhileRead(change+classes+
				"function put(into: { new (): object; low(): void }): void {\n"+
				"  Reflect.set(into, \"low\".trim(), change);\n}\nput(Base);\n", callsLow),
		},
		{
			name: "a namespace with an exported import", want: openTwice("Others["), ends: nil,
			source: madeWhileRead(change+spaces+
				"Object.defineProperty(Others, \"low\".trim(), { value: change });\n", callsLow),
		},
		{
			name: "a class that inherits nothing", want: []string{openWrite + "Base["}, ends: nil,
			source: madeWhileRead(change+
				"class Base { public static low(): void {} }\nclass kinds {\n  public static low(): void {}\n"+
				"  public constructor(public readonly size: number) {}\n}\n"+
				"Object.defineProperty(Base, \"low\".trim(), { value: change });\n", callsLow),
		},
	})
}

// TestNumberForAnEnumInACopy verifies that Object.assign is found under another name, too.
func TestNumberForAnEnumInACopy(test *testing.T) {
	test.Parallel()

	const levels = "enum Level { Low = 1, High = 2 }\nconst target: { level: Level } = { level: Level.Low };\n"

	notProven := []string{"[CP200] Contract not proven for { level: 7 }"}

	expectCases(test, []effectCase{
		{
			name: "under its own name", want: notProven, ends: nil,
			source: levels + "Object.assign(target, { level: 7 });\n",
		},
		{name: "under another name", want: notProven, ends: nil, source: levels +
			"const { assign: copy } = Object;\ncopy(target, { level: 7 });\n"},
	})
}
