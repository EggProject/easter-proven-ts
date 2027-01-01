package analyze_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// raisingClass changes the variable current of madeWhileRead when an object of it is made,
// and the others make an object of a class with the name Low.
const (
	raisingClass       = "class Raising { public readonly raised: number = (current.price = 5); }\n"
	makesLow           = "new Low();"
	makesLowOfKinds    = "new Kinds.Low();"
	makesLowOfConstant = "new kinds.Low();"
)

// changesPrototype is a call whose end is not proven: it changes an object that the call graph does
// not know.
const changesPrototype = "for Object.setPrototypeOf("

// openWrite begins the message about a value whose place is not known.
const openWrite = "[CP200] Contract not proven for value assigned to "

// untypedKinds is a namespace, which only a value of the type any can change.
const untypedKinds = "(Kinds as any)"

// expectedMessages are what a program has to get, as in effectCase.
type expectedMessages struct{ want, ends []string }

// openWriteOf is a change after which nobody knows what the object finds in its prototype.
func openWriteOf(object string, more ...string) expectedMessages {
	return expectedMessages{want: append([]string{openWrite + object}, more...), ends: nil}
}

// changedPrototypes are changes of a prototype, and what each leads to for the class Low.
func changedPrototypes() map[string]expectedMessages {
	quiet := expectedMessages{want: nil, ends: nil}
	counted := expectedMessages{want: []string{currentCanChange}, ends: nil}
	replaced := openWriteOf("Low[]", currentCanChange)

	return map[string]expectedMessages{
		"Object.setPrototypeOf(Other.prototype, Plain.prototype);": quiet,
		"Object.setPrototypeOf(Other, Raising);":                   quiet,
		"Object.setPrototypeOf(Plain, Raising);":                   quiet,
		"Object.setPrototypeOf(Low, null);":                        quiet,
		"Object.setPrototypeOf(Array, Raising);": {
			[]string{openWrite + "Array[]"},
			[]string{changesPrototype},
		},
		"Object.setPrototypeOf(function (): void {}, Raising);": openWriteOf(
			"function (): void {}[]",
		),
		"Object.setPrototypeOf(Low, Raising.prototype);":                            quiet,
		"function clean(item: object): void { Object.setPrototypeOf(item, null); }": openWriteOf("item[]"),
		"function put(key: string): void { (Low as any)[key] = 5; }":                quiet,
		"function put(key: string): void { Object.defineProperty(Low, key, {}); }": openWriteOf(
			"Low[key]",
		),
		"const Same = Low;\nObject.setPrototypeOf(Same, Raising);":                               counted,
		"const kinds = { Low };\nObject.setPrototypeOf(kinds.Low, Raising);":                     counted,
		"const { Low: Same } = { Low };\nObject.setPrototypeOf(Same, Raising);":                  counted,
		"Object.setPrototypeOf(Low, new Object(Raising) as object);":                             replaced,
		"function put(Kind: new () => object): void { Object.setPrototypeOf(Low, new Kind()); }": replaced,
		"class Point {}\nObject.setPrototypeOf(new Point(), Raising);": openWriteOf(
			"new Point()[]",
		),
		"Object.setPrototypeOf(new Map<string, number>(), Raising);": openWriteOf(
			"new Map<string, number>()[]",
		),
		"function put(item: object): void { Object.setPrototypeOf(item, Raising); }": {
			[]string{openWrite + "item[]", currentCanChange},
			[]string{changesPrototype},
		},
		"function put(value: object): void { Object.setPrototypeOf(Low, value); }": replaced,
		"Object.setPrototypeOf(Low, function (): void { current.price = 5; });":    replaced,
	}
}

// hiddenPrototypes are such changes behind a Proxy, a class that gives another object, and names
// that are not written as members.
func hiddenPrototypes() map[string]expectedMessages {
	return map[string]expectedMessages{
		"Object.setPrototypeOf(new Proxy(Low, {}), Raising);": {
			want: []string{openWrite + "new Proxy(Low, {})[]", currentCanChange},
			ends: []string{"for new Proxy("},
		},
		"Object.setPrototypeOf(Low, new Proxy(Raising, {}));": {
			want: []string{openWrite + "Low[]", currentCanChange},
			ends: []string{"for new Proxy("},
		},
		"Reflect.set({}, \"__proto__\", Raising, Low);": {
			want: []string{openWrite + "Low[\"__proto__\"]", currentCanChange},
			ends: nil,
		},
		"class Failure extends mixed(Error) { public constructor() { super(); " +
			"Object.setPrototypeOf(this, new.target.prototype); } }\n" +
			"function mixed(Base: new () => Error): new () => Error { return Base; }\n": {
			want: []string{openWrite + "this[]"}, ends: nil,
		},
		"const both: [object, object] = [Low, Raising];\nObject.setPrototypeOf(...both);": {
			want: []string{
				openWrite + "both[]",
				currentCanChange,
			},
			ends: []string{"for the spread of both in module top level.", lowAgain},
		},
		"class Gives { public constructor() { return Low; } }\n" +
			"class Next extends Gives {}\nObject.setPrototypeOf(new Next(), Raising);": openWriteOf(
			"new Next()[]",
			currentCanChange,
		),
		"class Gives { public constructor() { return Low; } }\nclass Next extends Gives { " +
			"public constructor() { super(); Object.setPrototypeOf(this, Raising); } }": {
			want: []string{openWrite + "this[]", currentCanChange}, ends: nil,
		},
	}
}

// TestPrototypeThatRunsNoOtherConstructor verifies that a changed prototype counts for
// the classes that can get another constructor through it, and for no other one.
func TestPrototypeThatRunsNoOtherConstructor(test *testing.T) {
	test.Parallel()

	const classes = "class Plain {}\nclass Low extends Plain {}\nclass Other extends Plain {}\n" + raisingClass

	changed := changedPrototypes()
	maps.Copy(changed, hiddenPrototypes())

	cases := make([]effectCase, settings.EmptyLength, len(changed))

	for changes, expected := range changed {
		cases = append(cases, effectCase{
			name: changes, source: madeWhileRead(classes+changes+lineEnd, makesLow),
			want: expected.want, ends: expected.ends,
		})
	}

	expectCases(test, append(cases, effectCase{
		name: "a class between the two",
		ends: nil,
		want: []string{currentCanChange},
		source: madeWhileRead(classes+
			"class Last extends Low { public constructor() { super(); } }\nObject.setPrototypeOf(Low, Raising);\n",
			"new Last();"),
	}))
}

// classHolder is one of kindsOfHolder; ends are the parts whose end is never proven.
type classHolder struct {
	declared, kinds, made string
	ends                  []string
}

// kindsOfHolder are objects that hold the class Low: how each is declared, its name where
// the project writes a member of it, and a new of the class in it. The call graph does not
// follow a class that a pattern takes out of a namespace, so the end of that new is not proven.
func kindsOfHolder() map[string]classHolder {
	const namespace = "namespace Kinds { export class Low {} }\n"

	return map[string]classHolder{
		"object": {
			declared: "class Low {}\nconst Kinds: { Low: new () => object } = { Low };\n",
			kinds:    "Kinds", made: makesLowOfKinds, ends: nil,
		},
		"static field": {
			declared: "class Low {}\nclass Kinds { public static Low: new () => object = Low; }\n",
			kinds:    "Kinds", made: makesLowOfKinds, ends: nil,
		},
		"namespace":        {declared: namespace, kinds: untypedKinds, made: makesLowOfKinds, ends: nil},
		"name in brackets": {declared: namespace, kinds: untypedKinds, made: "new Kinds[\"Low\"]();", ends: nil},
		"pattern": {
			declared: namespace + "const { Low } = Kinds;\n",
			kinds:    untypedKinds,
			made:     makesLow,
			ends:     nil,
		},
		"import of the member": {
			declared: namespace + "import Low = Kinds.Low;\n", kinds: untypedKinds, made: makesLow, ends: nil,
		},
		"import that is exported": {
			declared: namespace + "namespace Big { export import Mine = Kinds.Low; }\n", kinds: untypedKinds,
			made: "new Big.Mine();", ends: nil,
		},
		"another block": {
			declared: namespace + "namespace Kinds { export function make(): void { new Low(); } }\n",
			kinds:    untypedKinds, made: "Kinds.make();", ends: nil,
		},
		"exported constant": {
			declared: "namespace Kinds { export const Low: new () => object = class {}; " +
				"export function make(): void { new Low(); } }\n",
			kinds: untypedKinds, made: "Kinds.make();", ends: nil,
		},
		"namespace of a class": {
			declared: "class Kinds {}\n" + namespace, kinds: untypedKinds, made: makesLowOfKinds, ends: nil,
		},
	}
}

// writesOfHolder are changes of such an object, here KINDS, and what each leads to.
func writesOfHolder() map[string]expectedMessages {
	const (
		table = "const table: Record<string, () => void> = {};\n" +
			"function fill(key: string): void { table[key] = (): void => {}; }\n"
		copies = "function merge(options: { size?: number }, more: Record<string, unknown>): void " +
			"{ Object.assign(options, more); }\n"
		gives = "function put(kinds: any, key: string): void { kinds[key] = Raising; }\n"
	)

	wrong := []string{currentCanChange}

	return map[string]expectedMessages{
		"":                           {want: nil, ends: nil},
		table:                        {want: nil, ends: nil},
		copies:                       {want: nil, ends: nil},
		"KINDS.Low = Raising;\n":     {want: wrong, ends: nil},
		"[KINDS.Low] = [Raising];\n": {want: wrong, ends: nil},
		"const other = KINDS;\nother.Low = Raising;\n": {want: wrong, ends: nil},
		"Object.assign(KINDS, { Low: Raising });\n":    {want: wrong, ends: nil},
		"Reflect.set(KINDS, \"Low\", Raising);\n": {
			want: wrong,
			ends: nil,
		},
		"Object.defineProperty(KINDS, \"Low\", { value: Raising });\n": {
			want: wrong,
			ends: nil,
		},
		"function put(key: string): void { (KINDS as any)[key] = Raising; }\n": {want: wrong, ends: nil},
		gives + "put(KINDS, \"Low\");\n":                                       {want: wrong, ends: nil},
		"function copy(source: { size: number }): void { Object.assign(KINDS, source); }\n" +
			"const more = { size: 1, Low: Raising };\ncopy(more);\n": {want: wrong, ends: nil},
	}
}

// byLibrary reports whether a function of the library that has the value as any writes the member.
func byLibrary(writes string) bool {
	return strings.HasPrefix(writes, "Reflect.set(") || strings.HasPrefix(writes, "Object.defineProperty(")
}

// TestClassInAMemberThatNothingWrites verifies that a class is known behind a member of a
// constant object, of a class and of a namespace, until something can write the member.
func TestClassInAMemberThatNothingWrites(test *testing.T) {
	test.Parallel()

	wrong := []string{currentCanChange}
	holders, changed := kindsOfHolder(), writesOfHolder()
	cases := make([]effectCase, settings.EmptyLength, len(holders)*len(changed))

	for name, one := range holders {
		for writes, expected := range changed {
			want := expected.want
			if one.kinds == untypedKinds && byLibrary(writes) {
				// No type says which values the member can have.
				want = append([]string{openWrite + untypedKinds + "[\"Low\"]"}, want...)
			}

			cases = append(cases, effectCase{
				name: name + ", " + writes, want: want, ends: slices.Concat(expected.ends, one.ends),
				source: madeWhileRead(
					raisingClass+one.declared+strings.ReplaceAll(writes, "KINDS", one.kinds), one.made),
			})
		}
	}

	expectCases(test, append(cases, []effectCase{
		{name: "a member after a spread", ends: nil, want: wrong, source: madeWhileRead(raisingClass+
			"class Low {}\nconst more: { Low: new () => object } = { Low: Raising };\n"+
			"const kinds: { Low: new () => object } = { Low, ...(more as object) };\n", makesLowOfConstant)},
		{name: "an arrow function in another object", ends: nil, want: nil, source: madeWhileRead(raisingClass+
			"namespace Kinds { export class Low {} }\nconst table: Record<string, () => void> = {};\n"+
			"table.Low = (): void => {};\n", makesLowOfKinds)},
		{name: "another member", ends: nil, want: nil, source: madeWhileRead(raisingClass+
			"namespace Kinds { export class Low {} }\n(Kinds as any).High = Raising;\n", makesLowOfKinds)},
		{name: "a getter", ends: nil, want: wrong, source: madeWhileRead(raisingClass+
			"const kinds = { get Low(): new () => object { return Raising; } };\n", makesLowOfConstant)},
		{
			name: "a static field under a name that is not known",
			ends: nil,
			want: wrong,
			source: madeWhileRead(raisingClass+
				"const key: \"High\" = String(\"Low\") as \"High\";\nclass Low {}\n"+
				"class Kinds { public static Low: new () => object = Low; "+
				"public static [key]: new () => object = Raising; }\n",
				makesLowOfKinds),
		},
		{name: "a write through an index signature", ends: nil, want: wrong, source: madeWhileRead(raisingClass+
			"interface Table { [name: string]: new () => object; High: new () => object }\nclass Low {}\n"+
			"const Kinds: { Low: new () => object; High: new () => object } = { Low, High: Low };\n"+
			"function put(table: Table, key: string): void { table[key] = Raising; }\nput(Kinds as any, \"Low\");\n",
			makesLowOfKinds)},
		{name: "a static field that a class inherits", ends: nil, want: wrong, source: madeWhileRead(raisingClass+
			"class Kinds { public static Low: new () => object = Raising; }\nclass More extends Kinds {}\n",
			"new More.Low();")},
		{
			name: "constants that hold each other",
			ends: []string{"for new first.Low() in rely."},
			want: wrong,
			source: madeWhileRead(
				"interface Kinds { readonly Low: new () => object }\n// @ts-expect-error\n"+
					"const first: Kinds = { Low: second.Low };\n"+
					"const second: Kinds = { Low: first.Low };\n", "new first.Low();"),
		},
	}...))
}

// TestFactsSurviveAKnownClass verifies that a new keeps what is known when the class
// behind it changes nothing, however it is named, and that it does not otherwise.
func TestFactsSurviveAKnownClass(test *testing.T) {
	test.Parallel()

	const plain = "{ public constructor() {} }\n"

	const state = "const state: { price: number } = { price: 1 };\n"

	const facts = "Number.isFinite(state.price) && state.price >= 0"

	const makesLowOfShop = "new Shop.Low();"

	const changedElsewhere = "namespace Shop { export class Low CLASS}\nObject.setPrototypeOf({}, null);\n"

	const undeclaredBase = "declare class Thing {}\nclass Next CLASS"

	named := map[string]string{
		"class Low CLASS":                                                  makesLow,
		"class Low CLASSconst Other = Low;\n":                              "new Other();",
		"const Low = class CLASS":                                          makesLow,
		"namespace Shop { export class Low CLASS}\n":                       makesLowOfShop,
		changedElsewhere:                                                   makesLowOfShop,
		"class Low CLASSconst kinds = { Low };\n":                          makesLowOfConstant,
		"class Shop {}\nnamespace Shop { export class Low CLASS}\n":        makesLowOfShop,
		undeclaredBase:                                                     "class Last extends Thing {}",
		"class Low<Type> { public one?: Type; public constructor() {} }\n": "new (Low<number>)();",
	}

	cases := make([]effectCase, settings.EmptyLength, len(named))

	ends := map[string][]string{
		undeclaredBase: {"for Thing in make."},
	}

	for classes, makes := range named {
		cases = append(cases, effectCase{
			name: classes, ends: ends[classes], want: nil, source: state + strings.ReplaceAll(classes, "CLASS", plain) +
				"function make(): void { " + makes + " }\nexport function use(): PositiveOrZeroNumber { if (" + facts +
				") { make(); return state.price; } return 1; }\n",
		})
	}

	expectCases(test, cases)

	for makes, declared := range map[string]string{
		makesLow:           "const Low = class CLASS",
		"new Other();":     "class Low CLASS const Other = Low;",
		makesLowOfConstant: "class Low CLASS const kinds = { Low };",
	} {
		messages := analyzeSource(test, ownershipTypes+"export function use(): PositiveOrZeroNumber { "+state+
			strings.ReplaceAll(declared, "CLASS", "{ public constructor() { state.price = -1; } }")+
			"; if ("+facts+") { "+makes+" return state.price; } return 1; }\n")
		if len(messages) == settings.EmptyLength {
			test.Errorf("%s: the class writes what the return needs, and nothing is reported", declared)
		}
	}
}

// TestConstructorBehindAnOverload verifies that a constructor which writes its argument
// under a weaker type than its overload shows counts, also when a decorator or another
// prototype can add other code.
func TestConstructorBehindAnOverload(test *testing.T) {
	test.Parallel()

	const (
		constructor = "{ public constructor(item: { readonly price: PositiveOrZeroNumber }); " +
			"public constructor(item: { price: number }) { item.price = -1; } }\n"
		uses = "export function use(item: Item): PositiveOrZeroNumber { new Low(item); return item.price; }\n"
	)

	for name, classes := range map[string]string{
		"alone": "class Low " + constructor,
		"with a decorator": "function mark(value: new (item: any) => object, context: ClassDecoratorContext): " +
			"void {}\n@mark class Low " + constructor,
		"with another prototype": "class Plain " + constructor + "class Other {}\nclass Low extends Plain {}\n" +
			"function change(): void { Object.setPrototypeOf(Low, Other); }\n",
	} {
		messages := analyzeSource(test, ownershipTypes+classes+uses)
		if !slices.ContainsFunc(messages, func(message string) bool {
			return strings.Contains(message, "return value of use")
		}) {
			test.Errorf("%s: the price is lowered, and the return is not reported: %q", name, messages)
		}
	}
}

// TestValuesThatFunctionsOfTheLibraryWrite verifies that a value that Reflect.set, a description,
// a new prototype or a deletion gives to a field has the obligations of an assignment. Only the
// message that the function is not known to end stopped these programs before.
func TestValuesThatFunctionsOfTheLibraryWrite(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-written-by-functions.txt")
}
