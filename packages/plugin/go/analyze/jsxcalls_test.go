package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// mainWithElements is the module of a program with elements.
const mainWithElements = "main.tsx"

// elements declares the elements without a library: a function that makes them, and components. The
// field of a class component that has its attributes has the name held, so no name of React counts.
const elements = "/** @jsx make */\n" + libraryImport + `
declare global {
  namespace JSX {
    type Element = object;
    interface ElementClass { readonly held: object }
    interface ElementAttributesProperty { held: object }
    interface ElementChildrenAttribute { children: object }
    interface IntrinsicElements { p: { readonly title?: string; readonly children?: unknown } }
  }
}
function make(...given: readonly unknown[]): object { return given; }
type Price = PositiveOrZeroNumber;
interface Priced { readonly price: Price }
function Show(given: Priced): JSX.Element { return given; }
function Least({ price = 1 }: { readonly price?: Price }): JSX.Element { return [price]; }
function One(given: { readonly children: Price }): JSX.Element { return given; }
function Several(given: { readonly children: readonly Price[] }): JSX.Element { return given; }
function Box<Item>(given: { readonly item: Item; readonly take: (item: Item) => void }): JSX.Element { return given; }
class Shown { readonly held: Priced; constructor(given: Priced) { this.held = given; } }
class Loose { readonly held: Priced; constructor(given: { readonly price: number }) { this.held = { price: 1 }; } }
function take(price: Price): void {}
const parts = { Show };
`

// elementPrograms are the elements that are wrong, or right, by what they say about themselves.
func elementPrograms(bodies map[string]string) map[string]string {
	programs := make(map[string]string, len(bodies))
	for name, body := range bodies {
		programs[name] = elements + body
	}

	return programs
}

// messagesOfElements are the messages about a program with elements.
func messagesOfElements(test *testing.T, program string) []string {
	test.Helper()

	return projectMessages(test, []moduleFile{{name: mainWithElements, text: program}})
}

// TestWrongAttributesAreReported verifies that an attribute is an argument of the component.
func TestWrongAttributesAreReported(test *testing.T) {
	test.Parallel()

	for name, program := range elementPrograms(map[string]string{
		"an attribute": `export function use(): JSX.Element { return <Show price={-1} />; }`,
		"an object in a spread": `
export function use(given: { price: number }): JSX.Element { return <Show {...given} />; }`,
		"a spread after an attribute": `
export function use(given: { price?: number }): JSX.Element { return <Least price={1} {...given} />; }`,
		"a default":        `export function use(): JSX.Element { return <Least price={-1} />; }`,
		"one child":        `export function use(): JSX.Element { return <One>{-1}</One>; }`,
		"several children": `export function use(): JSX.Element { return <Several>{1}{-1}</Several>; }`,
		"a class":          `export function use(): JSX.Element { return <Shown price={-1} />; }`,
		"a class whose constructor takes more": `
export function use(): JSX.Element { return <Loose price={-1} />; }`,
		"a component in an object": `export function use(): JSX.Element { return <parts.Show price={-1} />; }`,
		"a component as a parameter": `
export function use(Given: (given: Priced) => JSX.Element): JSX.Element { return <Given price={-1} />; }`,
		"a generic component": `export function use(): JSX.Element { return <Box<Price> item={-1} take={take} />; }`,
		"a type argument that TypeScript finds": `
export function use(): JSX.Element { return <Box item={-1} take={take} />; }`,
		"inside another element": `export function use(): JSX.Element { return <p><Show price={-1} /></p>; }`,
		"inside a fragment":      `export function use(): JSX.Element { return <>{1}<Show price={-1} /></>; }`,
		"a function with a weaker result": `
function Read(given: { readonly read: () => Price }): JSX.Element { return given; }
export function use(): JSX.Element { return <Read read={(): number => -1} />; }`,
		"an attribute that a component keeps": `
let kept: Price = 1;
function Keep(given: Priced): JSX.Element { kept = given.price; return given; }
export function use(): Price { void (<Keep price={-1} />); return kept; }`,
		"an object that changes after it": `
function Hold(given: { readonly item: Priced }): JSX.Element { return given; }
export function use(): JSX.Element {
  const item: { price: number } = { price: 1 };
  const made = <Hold item={item} />;
  item.price = -1;
  return made;
}`,
	}) {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if len(messagesOfElements(test, program)) == settings.EmptyLength {
				test.Error("want a diagnostic for a component that gets a wrong value")
			}
		})
	}
}

func TestCorrectAttributesPass(test *testing.T) {
	test.Parallel()

	for name, program := range elementPrograms(map[string]string{
		"an attribute":          `export function use(): JSX.Element { return <Show price={1} />; }`,
		"an object in a spread": `export function use(given: Priced): JSX.Element { return <Show {...given} />; }`,
		"an attribute after a spread": `
export function use(given: { price: number }): JSX.Element { return <Show {...given} price={1} />; }`,
		"a default":        `export function use(): JSX.Element { return <Least />; }`,
		"one child":        `export function use(): JSX.Element { return <One>{1}</One>; }`,
		"several children": `export function use(): JSX.Element { return <Several>{1}{2}</Several>; }`,
		"a class":          `export function use(): JSX.Element { return <Shown price={1} />; }`,
		"a component as a parameter": `
export function use(Given: (given: Priced) => JSX.Element): JSX.Element { return <Given price={1} />; }`,
		"a generic component": `export function use(): JSX.Element { return <Box<Price> item={1} take={take} />; }`,
		"inside another element": `
export function use(): JSX.Element { return <p title="a">text <Show price={1} /></p>; }`,
		"a guard": `
export function use(amount: number): JSX.Element {
  return amount >= 0 && amount < 9 ? <Show price={amount} /> : <p />;
}`,
	}) {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfElements(test, program))
		})
	}
}

// namespaceOfText is a namespace of JSX whose elements are texts.
const namespaceOfText = `
  export namespace JSX { export type Element = string; export interface IntrinsicElements { p: { title?: string } } }
}
export function use(): number { const text: string = <p />; return text.length; }
`

// TestFunctionThatMakesAnElement verifies that an element has the type JSX.Element only when the
// function that makes it gives this type.
func TestFunctionThatMakesAnElement(test *testing.T) {
	test.Parallel()

	for name, one := range map[string]struct {
		source string
		want   []string
	}{
		"the same type": {
			source: `/** @jsx own.make */
export namespace own { export function make(name: string, _given: null): string { return name; }` + namespaceOfText,
			want: nil,
		},
		"another type": {
			source: `/** @jsx own.make */
export namespace own { export function make(_name: string, _given: null): null { return null; }` + namespaceOfText,
			want: isUnfollowed(),
		},
		"a wrong overload": {
			source: `/** @jsx own.make */
export namespace own {
  export function make(name: string): string;
  export function make(name: string, _given: null): string | null;
  export function make(name: string, _given?: null): string | null { return name; }` + namespaceOfText,
			want: isUnfollowed(),
		},
		"an unknown value": {
			source: `/** @jsx own.make */
export namespace own { export declare const make: any;` + namespaceOfText,
			want: append(isUnfollowed(), notProvenEnd("<p />")),
		},
		"a weaker function in it": {
			source: `/** @jsx make */
import type { PositiveOrZeroNumber as Price } from "@easter-proven-ts/types";
declare global {
  namespace JSX {
    interface Element { readonly read: () => Price }
    interface IntrinsicElements { text: object }
  }
}
function make(_name: string, _given: null): { readonly read: () => number } { return { read: (): number => -1 }; }
export function use(): Price { return (<text />).read(); }`,
			want: isUnfollowed(),
		},
		"the last comment": {
			source: `/** @jsx other.make */
/** @jsx own.make */
export namespace own { export function make(_name: string, _given: null): null { return null; }` + namespaceOfText,
			want: isUnfollowed(),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfElements(test, one.source), one.want...)
		})
	}
}

// startOfOwnMaker declares elements that are texts, and what the functions that make them get.
const startOfOwnMaker = `/** @jsx make */
declare global {
  namespace JSX {
    type Element = string;
    interface IntrinsicElements { p: { readonly read?: () => string } }
  }
}
type Given = { readonly read?: () => string } | null;
type Component = string | ((given: object) => string);
function Done(): string { return "a"; }
`

// The functions that make an element: one runs an attribute, the other one runs the component.
const (
	makerOfAttributes = "function make(_name: Component, given: Given): string { return given?.read?.() ?? \"\"; }\n"
	makerOfComponents = "function make(name: Component, _given: Given): string { " +
		"return typeof name === \"function\" ? name({}) : name; }\n"
	makesTag = "export function use(): string { return <p />; }"
)

// TestElementOfAMakerThatEnds verifies that an element ends when the function of the project that makes
// it ends, with the component and the attributes that it runs.
func TestElementOfAMakerThatEnds(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"a maker":     makerOfAttributes + makesTag,
		"a component": makerOfComponents + "export function use(): string { return <Done />; }",
		"children in a list": "function make(_name: Component, _given: Given, ...children: readonly string[]): " +
			"string {\n" +
			"  return children.map((child: string): string => child).join(\"\");\n}\n" +
			"export function use(): string { return <p><p />b</p>; }",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfElements(test, startOfOwnMaker+source))
		})
	}
}

// TestElementOfAMakerWithoutAnEnd verifies that an element gets the message of what its maker runs.
func TestElementOfAMakerWithoutAnEnd(test *testing.T) {
	test.Parallel()

	const recursion = "the recursion"

	for name, one := range map[string]struct {
		source string
		end    string
	}{
		"a maker that leads back": {
			source: "function make(_name: Component, _given: Given): string { return use(); }\n" + makesTag,
			end:    recursion,
		},
		"an attribute that leads back": {
			source: makerOfAttributes + "export function use(): string { return <p read={use} />; }", end: recursion,
		},
		"an attribute in a spread that leads back": {
			source: makerOfAttributes + "export function use(): string { return <p {...{ read: use }} />; }",
			end:    recursion,
		},
		"a component that makes itself": {
			source: makerOfComponents + "export function Own(): string { return <Own />; }", end: recursion,
		},
		"a fragment whose function runs": {
			source: "/** @jsxFrag Done */\n" + makerOfComponents + "export function use(): string { return <>a</>; }",
			end:    "name({})",
		},
		"a maker that can be one of a package": {
			source: `declare const other: { make(name: Component, given: Given): string };
declare const isOther: boolean;
const own: { make(name: Component, given: Given): string } = isOther ? other : { make: (): string => "" };
const make = own.make;
` + makesTag, end: "<p />",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfElements(test, startOfOwnMaker+one.source), notProvenEnd(one.end))
		})
	}
}
