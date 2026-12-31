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
	putIntoOthers = "function put(key: string): void { (others as any)[key] = hidden; }\nput(\"low\");\n"
	listOfNames   = "const names: Record<string, { readonly name: string }> = {};\n"
)

// TestWriteCountsByWhatItCanWrite verifies that the project replaces a class in a member
// where a call or an assignment can write one there, also when the type of the value or of
// the object does not show it.
func TestWriteCountsByWhatItCanWrite(test *testing.T) {
	test.Parallel()

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "an unknown name gets a hidden class", want: wrong, source: madeWhileRead(
			raisingClass+lowClass+typedKinds+raisingUnderAName+putUnderAKey, makesLowOfConstant)},
		{name: "a hidden class is defined", want: wrong, source: madeWhileRead(
			raisingClass+lowClass+typedKinds+raisingUnderAName+defineUnderKey, makesLowOfConstant)},
		{name: "an object without a written type", want: wrong, source: madeWhileRead(
			raisingClass+lowClass+plainKinds+raisingUnderAName+putUnderAKey, makesLowOfConstant)},
		{name: "a definition in an object without a written type", want: wrong, source: madeWhileRead(
			raisingClass+lowClass+plainKinds+raisingUnderAName+defineUnderKey, makesLowOfConstant)},
		{name: "a class of a namespace", want: wrong, source: madeWhileRead(raisingClass+kindsOfSpace+raisingUnderAName+
			"function put(key: string): void { (Kinds as any)[key] = hidden; }\nput(\"Low\");\n", makesLowOfKinds)},
		{name: "a namespace and a function of the library in brackets", want: wrong, source: madeWhileRead(
			raisingClass+kindsOfSpace+"(globalThis as any)[\"Object\"][\"assign\"](Kinds, { Low: Raising });\n",
			makesLowOfKinds)},
		{name: "the class itself", want: wrong, source: madeWhileRead(raisingClass+lowClass+typedKinds+
			"function put(key: string): void { (kinds as any)[key] = Raising; }\nput(\"Low\");\n", makesLowOfConstant)},
		{name: "a hidden function", want: wrong, source: madeWhileRead(
			calledKinds+changingFunction+"(kinds as any)[\"low\".trim()] = hidden;\n",
			callsLow,
		)},
		{name: "a hidden function through a parameter", want: wrong, source: madeWhileRead(calledKinds+changingFunction+
			"function put(into: any, key: string, value: { readonly name: string }): void { into[key] = value; }\n"+
			"put(kinds, \"low\", hidden);\n", callsLow)},
	})
}

// TestWriteThatCannotReachTheMember verifies that neither the name of a method nor a write
// into another object replaces a member.
func TestWriteThatCannotReachTheMember(test *testing.T) {
	test.Parallel()

	raisingKinds := raisingClass + kindsOfSpace + "export const kinds = { Low: Raising };\n"

	expectCases(test, []effectCase{
		{name: "a page is opened", want: nil, source: madeWhileRead(
			raisingKinds+"export function go(url: string): void { location.assign(url); }\n", makesLowOfKinds)},
		{name: "a method assign of the project", want: nil, source: madeWhileRead(raisingKinds+
			"class Desk { public assign(name: string): string { return name; } }\nnew Desk().assign(\"a\");\n",
			makesLowOfKinds)},
		{name: "a known name in another object", want: nil, source: madeWhileRead(raisingClass+kindsOfSpace+
			"const kinds: { Low?: new () => object } = {};\nkinds.Low = Raising;\n", makesLowOfKinds)},
		{name: "a list of names", want: nil, source: madeWhileRead(raisingClass+lowClass+typedKinds+listOfNames+
			"export function fill(key: string): void { names[key] = { name: key }; }\n", makesLowOfConstant)},
		{name: "a list of names from a parameter", want: nil, source: madeWhileRead(
			raisingClass+lowClass+typedKinds+listOfNames+
				"function fill(key: string, value: { readonly name: string }): void { names[key] = value; }\n"+
				"fill(\"a\", { name: \"a\" });\n", makesLowOfConstant)},
		{name: "a function in another object", want: nil, source: madeWhileRead(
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
		{name: "a prototype that the project sets", want: wrong, source: madeWhileRead(calledKinds+otherKinds+
			changingFunction+putIntoOthers+"Object.setPrototypeOf(kinds, others);\n"+removes, callsLow)},
		{
			name: "a prototype in the literal",
			want: wrong,
			source: madeWhileRead(otherKinds+changingFunction+putIntoOthers+
				"const kinds = { __proto__: others, low: (): void => {} };\n"+removes, callsLow),
		},
		{name: "a spread of the other object", want: wrong, source: madeWhileRead(
			otherKinds+changingFunction+putIntoOthers+"const kinds = { ...others };\n", callsLow)},
		{name: "a copy of its members", want: wrong, source: madeWhileRead(
			calledKinds+otherKinds+changingFunction+putIntoOthers+"Object.assign(kinds, others);\n", callsLow)},
		{name: "a base class", want: wrong, source: madeWhileRead(raisingClass+raisingUnderAName+lowClass+
			"class Base { public static Low: new () => object = Low; }\n"+
			"class Kinds extends Base { public static override Low: new () => object = Low; }\n"+
			"function put(key: string): void { (Base as any)[key] = hidden; }\nput(\"Low\");\n"+
			"delete (Kinds as any).Low;\n", makesLowOfKinds)},
	})
}

// TestNumberForAnEnumInACopy verifies that Object.assign is found under another name, too.
func TestNumberForAnEnumInACopy(test *testing.T) {
	test.Parallel()

	const levels = "enum Level { Low = 1, High = 2 }\nconst target: { level: Level } = { level: Level.Low };\n"

	notProven := []string{"[CP200] Contract not proven for { level: 7 }"}

	expectCases(test, []effectCase{
		{name: "under its own name", want: notProven, source: levels + "Object.assign(target, { level: 7 });\n"},
		{name: "under another name", want: notProven, source: levels +
			"const { assign: copy } = Object;\ncopy(target, { level: 7 });\n"},
	})
}
