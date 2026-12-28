package analyze_test

import (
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

// TestPrototypeThatRunsNoOtherConstructor verifies that a changed prototype counts for
// the classes that can get another constructor through it, and for no other one.
func TestPrototypeThatRunsNoOtherConstructor(test *testing.T) {
	test.Parallel()

	const classes = "class Plain {}\nclass Low extends Plain {}\nclass Other extends Plain {}\n" + raisingClass

	wrong := []string{currentCanChange}

	changed := map[string][]string{
		"Object.setPrototypeOf(Other.prototype, Plain.prototype);":                               nil,
		"Object.setPrototypeOf(Other, Raising);":                                                 nil,
		"Object.setPrototypeOf(Plain, Raising);":                                                 nil,
		"Object.setPrototypeOf(Low, null);":                                                      nil,
		"Object.setPrototypeOf(Array, Raising);":                                                 nil,
		"Object.setPrototypeOf(function (): void {}, Raising);":                                  nil,
		"Object.setPrototypeOf(Low, Raising.prototype);":                                         nil,
		"function clean(item: object): void { Object.setPrototypeOf(item, null); }":              nil,
		"function put(key: string): void { (Low as any)[key] = 5; }":                             nil,
		"function put(key: string): void { Object.defineProperty(Low, key, {}); }":               nil,
		"const Same = Low;\nObject.setPrototypeOf(Same, Raising);":                               wrong,
		"const kinds = { Low };\nObject.setPrototypeOf(kinds.Low, Raising);":                     wrong,
		"const { Low: Same } = { Low };\nObject.setPrototypeOf(Same, Raising);":                  wrong,
		"Object.setPrototypeOf(Low, new Object(Raising) as object);":                             wrong,
		"function put(Kind: new () => object): void { Object.setPrototypeOf(Low, new Kind()); }": wrong,
		"class Point {}\nObject.setPrototypeOf(new Point(), Raising);":                           nil,
		"Object.setPrototypeOf(new Map<string, number>(), Raising);":                             nil,
		"function put(item: object): void { Object.setPrototypeOf(item, Raising); }":             wrong,
		"function put(value: object): void { Object.setPrototypeOf(Low, value); }":               wrong,
		"Object.setPrototypeOf(Low, function (): void { current.price = 5; });":                  wrong,
		"Object.setPrototypeOf(new Proxy(Low, {}), Raising);":                                    wrong,
		"Object.setPrototypeOf(Low, new Proxy(Raising, {}));":                                    wrong,
		"Reflect.set({}, \"__proto__\", Raising, Low);":                                          wrong,
		"class Failure extends mixed(Error) { public constructor() { super(); " +
			"Object.setPrototypeOf(this, new.target.prototype); } }\n" +
			"function mixed(Base: new () => Error): new () => Error { return Base; }\n": nil,
		"const both: [object, object] = [Low, Raising];\nObject.setPrototypeOf(...both);": wrong,
		"class Gives { public constructor() { return Low; } }\n" +
			"class Next extends Gives {}\nObject.setPrototypeOf(new Next(), Raising);": wrong,
		"class Gives { public constructor() { return Low; } }\nclass Next extends Gives { " +
			"public constructor() { super(); Object.setPrototypeOf(this, Raising); } }": wrong,
	}

	cases := make([]effectCase, settings.EmptyLength, len(changed))

	for changes, want := range changed {
		cases = append(cases, effectCase{
			name: changes, source: madeWhileRead(classes+changes+lineEnd, makesLow), want: want,
		})
	}

	expectCases(test, append(cases, effectCase{
		name: "a class between the two", want: wrong, source: madeWhileRead(classes+
			"class Last extends Low { public constructor() { super(); } }\nObject.setPrototypeOf(Low, Raising);\n",
			"new Last();"),
	}))
}

// kindsOfHolder are objects that hold the class Low: how each is declared, its name where
// the project writes a member of it, and a new of the class in it.
func kindsOfHolder() map[string]struct{ declared, kinds, made string } {
	const (
		namespace = "namespace Kinds { export class Low {} }\n"
		untyped   = "(Kinds as any)"
	)

	return map[string]struct{ declared, kinds, made string }{
		"object": {
			declared: "class Low {}\nconst Kinds: { Low: new () => object } = { Low };\n",
			kinds:    "Kinds", made: makesLowOfKinds,
		},
		"static field": {
			declared: "class Low {}\nclass Kinds { public static Low: new () => object = Low; }\n",
			kinds:    "Kinds", made: makesLowOfKinds,
		},
		"namespace":        {declared: namespace, kinds: untyped, made: makesLowOfKinds},
		"name in brackets": {declared: namespace, kinds: untyped, made: "new Kinds[\"Low\"]();"},
		"pattern":          {declared: namespace + "const { Low } = Kinds;\n", kinds: untyped, made: makesLow},
		"import of the member": {
			declared: namespace + "import Low = Kinds.Low;\n", kinds: untyped, made: makesLow,
		},
		"import that is exported": {
			declared: namespace + "namespace Big { export import Mine = Kinds.Low; }\n", kinds: untyped,
			made: "new Big.Mine();",
		},
		"another block": {
			declared: namespace + "namespace Kinds { export function make(): void { new Low(); } }\n",
			kinds:    untyped, made: "Kinds.make();",
		},
		"exported constant": {
			declared: "namespace Kinds { export const Low: new () => object = class {}; " +
				"export function make(): void { new Low(); } }\n",
			kinds: untyped, made: "Kinds.make();",
		},
		"namespace of a class": {
			declared: "class Kinds {}\n" + namespace, kinds: untyped, made: makesLowOfKinds,
		},
	}
}

// writesOfHolder are changes of such an object, here KINDS, and what each leads to.
func writesOfHolder() map[string][]string {
	const (
		table = "const table: Record<string, () => void> = {};\n" +
			"function fill(key: string): void { table[key] = (): void => {}; }\n"
		copies = "function merge(options: { size?: number }, more: Record<string, unknown>): void " +
			"{ Object.assign(options, more); }\n"
		gives = "function put(kinds: any, key: string): void { kinds[key] = Raising; }\n"
	)

	wrong := []string{currentCanChange}

	return map[string][]string{
		"":                           nil,
		table:                        nil,
		copies:                       nil,
		"KINDS.Low = Raising;\n":     wrong,
		"[KINDS.Low] = [Raising];\n": wrong,
		"const other = KINDS;\nother.Low = Raising;\n":                         wrong,
		"Object.assign(KINDS, { Low: Raising });\n":                            wrong,
		"Reflect.set(KINDS, \"Low\", Raising);\n":                              wrong,
		"Object.defineProperty(KINDS, \"Low\", { value: Raising });\n":         wrong,
		"function put(key: string): void { (KINDS as any)[key] = Raising; }\n": wrong,
		gives + "put(KINDS, \"Low\");\n":                                       wrong,
		"function copy(source: { size: number }): void { Object.assign(KINDS, source); }\n" +
			"const more = { size: 1, Low: Raising };\ncopy(more);\n": wrong,
	}
}

// TestClassInAMemberThatNothingWrites verifies that a class is known behind a member of a
// constant object, of a class and of a namespace, until something can write the member.
func TestClassInAMemberThatNothingWrites(test *testing.T) {
	test.Parallel()

	wrong := []string{currentCanChange}
	holders, changed := kindsOfHolder(), writesOfHolder()
	cases := make([]effectCase, settings.EmptyLength, len(holders)*len(changed))

	for name, one := range holders {
		for writes, want := range changed {
			cases = append(cases, effectCase{
				name: name + ", " + writes, want: want, source: madeWhileRead(
					raisingClass+one.declared+strings.ReplaceAll(writes, "KINDS", one.kinds), one.made),
			})
		}
	}

	expectCases(test, append(cases, []effectCase{
		{name: "a member after a spread", want: wrong, source: madeWhileRead(raisingClass+
			"class Low {}\nconst more: { Low: new () => object } = { Low: Raising };\n"+
			"const kinds: { Low: new () => object } = { Low, ...(more as object) };\n", makesLowOfConstant)},
		{name: "an arrow function in another object", want: nil, source: madeWhileRead(raisingClass+
			"namespace Kinds { export class Low {} }\nconst table: Record<string, () => void> = {};\n"+
			"table.Low = (): void => {};\n", makesLowOfKinds)},
		{name: "another member", want: nil, source: madeWhileRead(raisingClass+
			"namespace Kinds { export class Low {} }\n(Kinds as any).High = Raising;\n", makesLowOfKinds)},
		{name: "a getter", want: wrong, source: madeWhileRead(raisingClass+
			"const kinds = { get Low(): new () => object { return Raising; } };\n", makesLowOfConstant)},
		{name: "a static field under a name that is not known", want: wrong, source: madeWhileRead(raisingClass+
			"const key: \"High\" = String(\"Low\") as \"High\";\nclass Low {}\n"+
			"class Kinds { public static Low: new () => object = Low; "+
			"public static [key]: new () => object = Raising; }\n",
			makesLowOfKinds)},
		{name: "a write through an index signature", want: wrong, source: madeWhileRead(raisingClass+
			"interface Table { [name: string]: new () => object; High: new () => object }\nclass Low {}\n"+
			"const Kinds: { Low: new () => object; High: new () => object } = { Low, High: Low };\n"+
			"function put(table: Table, key: string): void { table[key] = Raising; }\nput(Kinds as any, \"Low\");\n",
			makesLowOfKinds)},
		{name: "a static field that a class inherits", want: wrong, source: madeWhileRead(raisingClass+
			"class Kinds { public static Low: new () => object = Raising; }\nclass More extends Kinds {}\n",
			"new More.Low();")},
		{name: "constants that hold each other", want: wrong, source: madeWhileRead(
			"interface Kinds { readonly Low: new () => object }\n// @ts-expect-error\n"+
				"const first: Kinds = { Low: second.Low };\n"+
				"const second: Kinds = { Low: first.Low };\n", "new first.Low();")},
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

	named := map[string]string{
		"class Low CLASS":                            makesLow,
		"class Low CLASSconst Other = Low;\n":        "new Other();",
		"const Low = class CLASS":                    makesLow,
		"namespace Shop { export class Low CLASS}\n": makesLowOfShop,
		"namespace Shop { export class Low CLASS}\nObject.setPrototypeOf({}, null);\n": makesLowOfShop,
		"class Low CLASSconst kinds = { Low };\n":                                      makesLowOfConstant,
		"class Shop {}\nnamespace Shop { export class Low CLASS}\n":                    makesLowOfShop,
		"declare class Thing {}\nclass Next CLASS":                                     "class Last extends Thing {}",
		"class Low<Type> { public one?: Type; public constructor() {} }\n":             "new (Low<number>)();",
	}

	cases := make([]effectCase, settings.EmptyLength, len(named))

	for classes, makes := range named {
		cases = append(cases, effectCase{
			name: classes, want: nil, source: state + strings.ReplaceAll(classes, "CLASS", plain) +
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
