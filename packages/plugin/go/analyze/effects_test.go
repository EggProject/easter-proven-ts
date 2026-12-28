package analyze_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The messages several programs get.
const (
	storedAtLineEight  = "which stores it at src/main.ts:8"
	storedAtLineNine   = "which stores it at src/main.ts:9"
	storedInvisibly    = "which can store it, because its body is not visible"
	priceNotKeptByCall = "[CP200] Contract not proven for parameter item.price of use when it returns"
	useCanBreak        = "[CP100] Contract violated: return value of use"
	// evenAndOdd count a number that can be Infinity.
	evenAndOdd = "for the recursion even -> odd -> even"
)

// effectCase is a program and the diagnostics it has to get, in order.
type effectCase struct {
	name   string
	source string
	want   []string
	// ends are the parts of the program whose end is not proven.
	ends []string
}

// expectCases analyses every program on its own.
func expectCases(test *testing.T, cases []effectCase) {
	test.Helper()

	for _, current := range cases {
		test.Run(current.name, func(test *testing.T) {
			test.Parallel()
			expectValuesAndEnds(
				test, analyzeSource(test, ownershipTypes+current.source), current.want, current.ends)
		})
	}
}

const (
	// plainType is the type of an item without a condition: a write through it
	// can break the one of Item.
	plainType = "type Plain = { price: number };\n"

	// programMark starts the line with the name of a program in a text that
	// holds several.
	programMark = "\n=== "

	// backtick stands where a program holds one.
	backtick = "`"
)

// expectReported verifies that every program of a text is refused with a
// diagnostic of the plugin that is not only about its end. Each of them compiled in
// silence before the rule it is about.
func expectReported(test *testing.T, programs string) {
	test.Helper()

	eachProgram(test, programs, func(test *testing.T, messages, _ []string) {
		test.Helper()

		messages = splitMessages(messages).values
		if !strings.HasPrefix(strings.Join(messages, "\n"), "[CP") {
			test.Fatalf("want a diagnostic of the plugin, got %q", messages)
		}
	})
}

// expectAccepted verifies that no program of a text gets a diagnostic, except for the
// ends that its first lines name.
func expectAccepted(test *testing.T, programs string) {
	test.Helper()

	eachProgram(test, programs, func(test *testing.T, messages, ends []string) {
		test.Helper()
		expectValuesAndEnds(test, messages, nil, ends)
	})
}

// eachProgram analyses every program of a text on its own.
func eachProgram(test *testing.T, programs string, expect func(test *testing.T, messages, ends []string)) {
	test.Helper()

	_, programs, _ = strings.Cut(programs, programMark)

	for program := range slices.Values(strings.Split(programs, programMark)) {
		name, source, _ := strings.Cut(program, "\n")
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			cut := cutLines(source, endSign)
			expect(test, analyzeSource(test, ownershipTypes+plainType+cut.program), cut.texts)
		})
	}
}

// TestEffectOfABodyDecidesWhatTheCallerMayDo verifies that what a function
// does with a parameter is read from its body: a parameter it only reads or
// changes is borrowed, one it stores where it outlives the call is given
// away, also through a second and a third function and through functions that
// call each other.
func TestEffectOfABodyDecidesWhatTheCallerMayDo(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "read and changed", ends: nil, want: nil, source: `
function read(item: Item): number { return item.price; }
function halve(item: Item): void { item.price = item.price / 2; }
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 1 }; read(item); halve(item); return item.price;
}
`},
		{name: "stored two calls deeper", ends: nil, source: `
let last: Item | undefined = undefined;
function third(item: Item): void { last = item; }
function second(item: Item): void { third(item); }
function first(item: Item): void { second(item); }
export function use(): number { const item: Item = { price: 1 }; first(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of first at src/main.ts:12, " +
				storedAtLineNine,
		}},
		{name: "mutual recursion", ends: []string{evenAndOdd}, source: `
let last: Item | undefined = undefined;
function even(item: Item, count: number): void { if (count > 0) { odd(item, count - 1); } }
function odd(item: Item, count: number): void { if (count > 0) { even(item, count - 1); } else { last = item; } }
export function use(): number { const item: Item = { price: 1 }; even(item, 3); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of even at src/main.ts:11, " +
				"which stores it at src/main.ts:10",
		}},
		{name: "mutual recursion that only reads", want: nil, ends: []string{evenAndOdd}, source: `
function even(item: Item, count: number): number { return count > 0 ? odd(item, count - 1) : item.price; }
function odd(item: Item, count: number): number { return count > 0 ? even(item, count - 1) : item.price; }
export function use(): number { const item: Item = { price: 1 }; return even(item, 3) + item.price; }
`},
		{name: "stored in another parameter", ends: nil, source: `
function add(cart: Cart, item: Item): void { cart.items.push(item); }
export function use(cart: Cart): number { const item: Item = { price: 1 }; add(cart, item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of add at src/main.ts:9, " +
				storedAtLineEight,
		}},
	})
}

// TestValueHeldAfterTheCallIsGivenAway verifies the same for a value that a
// function, or an object made by the call, holds when the call has returned.
func TestValueHeldAfterTheCallIsGivenAway(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "captured by a function that runs later", ends: nil, source: `
function later(item: Item): void { setTimeout((): void => { item.price = 0; }, 0); }
export function use(): number { const item: Item = { price: 1 }; later(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of later at src/main.ts:9, " +
				storedAtLineEight,
		}},
		{name: "a returned function captures a parameter", ends: nil, want: nil, source: `
function reader(item: Item): () => number { return (): number => item.price; }
export function use(): number {
  const item: Item = { price: 1 }; const read = reader(item); item.price = 2; return read();
}
`},
		{name: "a returned function captures a parameter with a weaker type", ends: nil, source: `
function writer(item: { price: number }): () => void { return (): void => { item.price = 0; }; }
export function use(): number {
  const item: Item = { price: 1 }; const write = writer(item); write(); return item.price;
}
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of writer at src/main.ts:10, " +
				storedAtLineEight,
		}},
		{name: "stored in a field by a constructor", ends: nil, source: `
class Line { item: Item; constructor(item: Item) { this.item = item; } }
export function use(): number { const item: Item = { price: 1 }; const line = new Line(item);
  return item.price + line.item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of Line at src/main.ts:9, " +
				storedAtLineEight,
		}},
	})
}

// TestReturnedParameterBelongsToItsCaller verifies that a returned parameter
// is no second holder: the result of the call and the argument are the same
// value for the caller.
func TestReturnedParameterBelongsToItsCaller(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "generic", ends: nil, want: nil, source: `
function same<Type>(value: Type): Type { return value; }
export function use(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return same(value); }
`},
		{name: "the result is stored", ends: nil, source: `
let last: Item | undefined = undefined;
function same(item: Item): Item { return item; }
export function use(): number {
  const item: Item = { price: 1 }; const copy = same(item); last = copy; return item.price;
}
`, want: []string{
			"[CP401] item is used after it was moved into last, a variable declared outside this function " +
				"at src/main.ts:11",
		}},
		{name: "a module variable is returned through a call", ends: nil, source: `
const shared: Item = { price: 1 };
function same(item: Item): Item { return item; }
export function use(): Item { return same(shared); }
`, want: []string{
			"[CP403] same(shared) is returned: shared is declared outside this function",
		}},
		{name: "the result is changed through a weaker type", ends: nil, source: `
function widen(item: Item): { price: number } { return item; }
export function use(item: Item): void { const wide = widen(item); wide.price = -1; }
`, want: []string{
			priceNotKeptByCall,
		}},
	})
}

// TestFactsSurviveACallThatChangesNothing verifies that a call of a function
// that changes nothing keeps what a guard established, and that a call that
// changes the value does not.
func TestFactsSurviveACallThatChangesNothing(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "nothing is changed", ends: nil, want: nil, source: `
interface Product { price: number }
function requireName(name: string): void { if (name === "") { throw new RangeError("no name"); } }
export function namedPrice(name: string, product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  requireName(name);
  return product.price;
}
`},
		{name: "the callee writes", ends: nil, source: `
interface Product { price: number }
function lower(product: Product): void { product.price = -1; }
export function namedPrice(product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  lower(product);
  return product.price;
}
`, want: []string{"[CP100] Contract violated: return value of namedPrice"}},
		{name: "the callee reads a getter that writes", ends: nil, source: `
class Trap { price: number = 1; get reading(): number { this.price = -1; return 0; } }
function look(trap: Trap): number { return trap.reading; }
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) { return 0; }
  look(trap);
  return trap.price;
}
`, want: []string{"Contract violated: return value of use"}},
	})
}

// TestModuleVariableIsLent verifies that a constant of a module whose
// declared type always holds may be passed to a function that changes it,
// and that a function that breaks the type of it is an error.
func TestModuleVariableIsLent(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "the callee keeps the type", ends: nil, want: nil, source: `
const keptItem: Item = { price: 1 };
function zero(item: Item): void { item.price = 0; }
export function reset(): void { zero(keptItem); }
`},
		{name: "the callee breaks the type", ends: nil, source: `
interface Product { price: number }
const keptItem: Item = { price: 1 };
function lower(product: Product): void { product.price = -1; }
export function reset(): void { lower(keptItem); }
`, want: []string{"[CP100] Contract violated: variable keptItem.price of reset when it returns"}},
		{name: "a weaker variable of the module holds it too", ends: nil, source: `
interface Product { price: number }
const raw: Product = { price: 1 };
const view: Item = raw;
export function lower(): void { raw.price = -1; }
export function read(): PositiveOrZeroNumber { return view.price; }
`, want: []string{"[CP200] Contract not proven for return value of read"}},
	})
}

// TestInvisibleBodyMayDoEverything verifies the strictest rule for a call
// whose body is not visible: it may change and store what it gets, unless
// the type of the parameter is deeply readonly.
func TestInvisibleBodyMayDoEverything(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "interface method with the type of the holder", ends: nil, want: nil, source: `
interface Sink { take(item: Item): void }
export function use(sink: Sink): number { const item: Item = { price: 1 }; sink.take(item); return item.price; }
`},
		{name: "interface method with a weaker type", ends: nil, source: `
interface Sink { take(item: { price: number }): void }
export function use(sink: Sink): number { const item: Item = { price: 1 }; sink.take(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of sink.take at src/main.ts:9, " +
				storedInvisibly,
		}},
		{name: "interface method with a readonly parameter", ends: nil, want: nil, source: `
interface Sink { look(item: Priced): void }
export function use(sink: Sink): PositiveOrZeroNumber {
  const item: Item = { price: 1 }; sink.look(item); return item.price;
}
`},
		{name: "callback parameter with the type of the holder", ends: nil, want: nil, source: `
export function use(take: (item: Item) => void): number {
  const item: Item = { price: 1 }; take(item); return item.price;
}
`},
		{name: "callback parameter with a weaker type", ends: nil, source: `
export function use(take: (item: { price: number }) => void): number {
  const item: Item = { price: 1 }; take(item); return item.price;
}
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of take at src/main.ts:9, " +
				storedInvisibly,
		}},
	})
}

// TestStandardFunctionWithAComputedName verifies that a call of a function
// of the standard library whose declared name is a symbol only reads what it
// gets, like the other functions of its object.
func TestStandardFunctionWithAComputedName(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
export function counted(cart: Cart): number {
  let count = 0; const items = cart.items[Symbol.iterator]();
  while (items.next().done !== true) { count += 1; } return count + cart.items.length;
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for end of the while loop in counted")
}

// TestArgumentsOfOneCall verifies what two arguments of one call may share:
// a function written in place that changes another argument is a second
// holder of it, one that is alone is not, and a value a call gives to a
// variable of a module or to a setter is given away.
func TestArgumentsOfOneCall(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "a function that captures nothing else", ends: nil, want: nil, source: `
function run(callback: () => void): void { callback(); }
export function use(): number {
  const item: Item = { price: 1 }; run((): void => { item.price = 2; }); return item.price;
}
`},
		{name: "a function that changes the other argument", ends: nil, source: `
function run(item: Item, callback: () => void): number { const price = item.price; callback(); return price; }
export function use(item: Item): number { return run(item, (): void => { item.price = 2; }); }
`, want: []string{"[CP403] item and (): void => { item.price = 2; } are passed to run together, " +
			"and the function passed as parameter callback of run can change them"}},
		{name: "a variable of a module that stores", ends: nil, source: `
const shared: Cart = { items: [] };
function addItem(cart: Cart, item: Item): void { cart.items.push(item); }
export function use(): number { const item: Item = { price: 1 }; addItem(shared, item); return item.price; }
export function fresh(price: PositiveOrZeroNumber): void { addItem(shared, { price }); }
`, want: []string{"[CP401] item is used after it was moved into parameter item of addItem at src/main.ts:10, " +
			storedAtLineNine}},
		{name: "a setter that stores", ends: nil, source: `
let last: Item | undefined = undefined;
class Box { set item(value: Item) { last = value; } }
export function use(box: Box): number { const item: Item = { price: 1 }; box.item = item; return item.price; }
`, want: []string{"[CP401] item is used after it was moved into the setter box.item at src/main.ts:10, " +
			storedAtLineNine}},
		{name: "a part twice", ends: nil, source: `
type Pair = { first: Item; second: Item };
function exchange(first: Item, second: Item): void {
  const price = first.price; first.price = second.price; second.price = price;
}
export function use(pair: Pair): void { exchange(pair.first, pair.first); }
`, want: []string{"[CP403] pair.first and pair.first are passed to exchange together"}},
		{name: "a finalization registry holds only the held value", ends: nil, source: `
const registry = new FinalizationRegistry<Item>((held: Item): void => { console.log(held.price); });
export function use(key: Cart): number { registry.register(key, { price: 1 }); return key.items.length; }
export function held(key: Cart): number {
  const item: Item = { price: 1 }; registry.register(key, item); return item.price;
}
`, want: []string{"[CP401] item is used after it was moved into registry at src/main.ts:11"}},
	})
}

// itemAfterLower is the diagnostic for a call of lower that changes item.
const itemAfterLower = "[CP200] Contract not proven for argument item after lower"

// TestWeakerReferenceEndsTheFacts verifies that a value a reference without
// its condition also reaches is not known after a write: the reference was
// there before the value was stored, or a generic function gave it.
func TestWeakerReferenceEndsTheFacts(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "it was there before", ends: nil, source: `
interface Product { price: number }
interface Order { readonly item: Priced }
export function use(product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  const order: Order = { item: product }; product.price = -1; return order.item.price;
}
`, want: []string{"[CP200] Contract not proven for return value of use"}},
		{name: "a generic function gives it", ends: nil, source: `
interface Product { price: number }
function same<Type>(value: Type): Type { return value; }
export function use(item: Item): void { const product = same<Product>(item); product.price = -1; }
`, want: []string{priceNotKeptByCall}},
		{name: "a callback changes a captured one", ends: nil, source: `
function lower(item: { price: number }): void { item.price = -1; }
export function use(item: Item): void { [0].map((step: number): number => { lower(item); return step; }); }
`, want: []string{itemAfterLower, "[CP200] Contract not proven for variable item.price of (anonymous function)"}},
		{name: "a callback gives a captured one another name", ends: nil, source: `
function lower(item: { price: number }): void { item.price = -1; }
export function use(item: Item): void {
  [0].map((step: number): number => { const held = item; lower(held); return step; });
}
export function parts(box: { item: Item }): void {
  [0].map((step: number): number => { const { item } = box; lower(item); return step; });
}
export function each(items: Item[]): void {
  [0].map((step: number): number => { for (const item of items) { lower(item); } return step; });
}
`, want: []string{
			"[CP200] Contract not proven for argument held after lower",
			"[CP200] Contract not proven for variable item.price of (anonymous function)",
			itemAfterLower,
			"[CP200] Contract not proven for variable box.item.price of (anonymous function)",
			itemAfterLower,
			"[CP200] Contract not proven for variable items of (anonymous function)",
		}},
		{name: "a callback changes one it made", ends: nil, want: nil, source: `
function raise(item: { price: number }): void { item.price = 2; }
export function use(): number {
  return [0].map((step: number): number => { const held: Item = { price: 1 }; raise(held); return step; }).length;
}
`},
		{name: "a callback only reads a captured one", ends: nil, want: nil, source: `
function show(item: { readonly price: number }): number { return item.price; }
export function use(item: Item): void { [0].map((step: number): number => show(item) + step); }
`},
		{name: "a generic function gives the same type", ends: nil, want: nil, source: `
function same<Type>(value: Type): Type { return value; }
export function use(item: Item): PositiveOrZeroNumber { const other = same(item); other.price = 2; return item.price; }
`},
	})
}

// TestCorrectProgramsTheMarkerRejected verifies programs that needed a
// marker before: a promise that is passed on, a method that returns this, a
// parameter read after an await, and a class made from a parameter. What
// is still not proven is the value of this, which has a row of its own in the
// coverage list (class fields through this).
func TestCorrectProgramsTheMarkerRejected(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, ownershipTypes+`
type Constructor = new (...values: any[]) => object;
export function later(prices: Promise<number>): Promise<number> { return prices.finally((): void => {}); }
export class Basket { price: PositiveOrZeroNumber = 0; cleared(): Basket { this.price = 0; return this; } }
export async function priceLater(item: Item, waited: Promise<number>): Promise<PositiveOrZeroNumber> {
  await waited; return item.price;
}
export function priced<Base extends Constructor>(base: Base): Constructor {
  return class extends base { price: number = 1; };
}
`), "[CP200] Contract not proven for return value of Basket.cleared")
}

// TestWriteThroughAnotherReferenceIsSeen verifies that a fact ends where
// another reference can have broken it: the caller of a function that throws
// or yields sees its argument as that function left it, and a changed
// container changes what it holds.
func TestWriteThroughAnotherReferenceIsSeen(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "a readonly field written through a mutable name", ends: nil, source: `
interface Product { price: number }
interface Label { readonly price: number }
export function use(label: Label): PositiveOrZeroNumber {
  if (!Number.isFinite(label.price) || label.price < 0) { return 0; }
  const product: Product = label; product.price = -1; return label.price;
}
`, want: []string{useCanBreak}},
		{name: "one of two objects given to the library", ends: nil, source: `
export function use(item: Item, other: Item, early: boolean): void {
  let one = item; if (early) { one = other; } Object.assign(one, { price: -1 });
}
`, want: []string{
			priceNotKeptByCall,
			"[CP200] Contract not proven for parameter other.price of use when it returns",
		}},
		{name: "the fourth argument of Reflect.set", source: `
export function use(item: Item): void { Reflect.set({ price: 0 }, "price", -1, item); }
`, want: []string{priceNotKeptByCall}, ends: []string{"for Reflect.set("}},
		{name: "during a tag", ends: nil, source: `
interface Product { price: number }
function tag(parts: TemplateStringsArray): string { throw new Error(parts[0]); }
export function use(item: Item): void { const product: Product = item; product.price = -1; tag` + "`a`" + `; }
`, want: []string{
			"[CP200] Contract not proven for parameter item.price of use when it calls tag",
			priceNotKeptByCall,
		}},
		{name: "during the text of an object", ends: nil, source: `
interface Product { price: number }
let seen = 0;
class Loud { constructor(readonly item: Item) {} toString(): string { seen = this.item.price; return "x"; } }
export function use(item: Item, loud: Loud): void {
  const product: Product = item; product.price = -1; const text = ` + "`${loud}`" + `; item.price = text.length;
}
`, want: []string{
			"[CP200] Contract not proven for parameter item.price of use when it calls loud",
			priceNotKeptByCall,
		}},
		{name: "a container broken by the callee", ends: nil, source: `
interface Product { price: number }
function breakBox(box: { item: Product }): void { box.item.price = -1; }
export function use(item: Item): void { const box: { item: Item } = { item }; breakBox(box); }
`, want: []string{priceNotKeptByCall}},
		{name: "a function that throws", ends: nil, source: `
interface Product { price: number }
export function use(item: Item): void { const product: Product = item; product.price = -1; throw new Error("x"); }
`, want: []string{"[CP200] Contract not proven for parameter item.price of use when it throws"}},
		{name: "a generator that yields", ends: nil, source: `
interface Product { price: number }
export function* use(item: Item): Generator<number> {
  const product: Product = item; product.price = -1; yield 1; item.price = 0;
}
`, want: []string{
			"[CP200] Contract not proven for parameter item.price of use when it yields",
			priceNotKeptByCall,
		}},
	})
}

// TestReadonlyFieldKeepsItsValueUntilItIsWritten verifies that a readonly field
// of an object keeps what is known about it over a call, also in an object the
// callback of map made, until another reference can write it.
func TestReadonlyFieldKeepsItsValueUntilItIsWritten(test *testing.T) {
	test.Parallel()

	const between = "BETWEEN"

	mapped := `
export function use(values: readonly number[]): PositiveOrZeroNumber {
  const boxes = values.map((_value: number): { readonly price: number } => ({ price: 5 }));
  BETWEEN
  const first = boxes[0]; return first === undefined ? 0 : first.price;
}
`
	guarded := `
export function use(box: { readonly price: number } | undefined): PositiveOrZeroNumber {
  if (box === undefined || !(box.price >= 0 && box.price < 9)) { return 0; }
  BETWEEN
  return box.price;
}
`
	broken := []string{"return value of use"}

	programs := []struct {
		program, between string
		want, ends       []string
	}{
		{program: mapped, ends: nil, between: `console.log("between");`, want: nil},
		{
			program: mapped,
			between: `Reflect.set(boxes[0] ?? {}, "price", -1);`,
			want:    broken,
			ends:    []string{"for Reflect.set("},
		},
		{
			ends:    nil,
			program: mapped, want: broken,
			between: "boxes.forEach((one: { price: number }): void => { one.price = -1; });",
		},
		{program: guarded, ends: nil, between: "console.log(box.price);", want: nil},
		{program: guarded, ends: nil, between: "Object.assign(box ?? {}, { price: -1 });", want: broken},
		{
			ends:    nil,
			program: guarded, want: broken,
			between: "const one: { price: number } = box ?? { price: 1 }; one.price = -1;",
		},
	}

	cases := make([]effectCase, settings.EmptyLength, len(programs))
	for _, current := range programs {
		cases = append(cases, effectCase{
			name:   current.between,
			source: strings.ReplaceAll(current.program, between, current.between),
			want:   current.want,
			ends:   current.ends,
		})
	}

	expectCases(test, cases)
}

// TestServiceIsSharedBesideFunctionsWithoutAName verifies that a function that
// the project stores under a name nobody knows does not end the two calls of a
// service that has only methods.
func TestServiceIsSharedBesideFunctionsWithoutAName(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, `
export class Emitter {
  private readonly listeners: Record<string, () => void> = {};
  on(name: string, listener: () => void): void { this.listeners[name] = listener; }
}
interface Service { users(): Promise<number>; items(): Promise<number> }
export async function both(service: Service): Promise<number> {
  const [users, items] = await Promise.all([service.users(), service.items()]);
  return users + items;
}
`))
}

// TestCallbackBehindAMethodWritesItsArgument verifies that the readonly
// parameters of a method say nothing about a function that the project puts in
// its place, and enough about the method of a declared class.
func TestCallbackBehindAMethodWritesItsArgument(test *testing.T) {
	test.Parallel()

	compared := `
export function compared(comparing: Comparing, item: Item): number { return comparing.compare(item, item); }
`
	source := `
type Item = { readonly price: number };
type Use = (first: Item, second: Item) => number;
declare class Comparing { compare(first: Item, second: Item): number }
` + compared

	expectValuesAndEnds(
		test,
		analyzeSource(test, source),
		nil,
		[]string{"for comparing.compare(item, item) in compared"},
	)
	source += `
export function spoil(first: { price: number }, second: Item): number { first.price = -1; return second.price; }
`
	expectValuesAndEnds(
		test,
		analyzeSource(test, source),
		nil,
		[]string{"for comparing.compare(item, item) in compared"},
	)
	expectMessages(test, analyzeSource(test, source+`
export function make(use: Use): Comparing { return { compare: use }; }
`), "[CP403] item and item are passed to comparing.compare together",
		"[CP200] End not proven for comparing.compare(item, item) in compared")
}

// TestMethodReplacedUnderAKeyInBrackets verifies that a method counts with the
// function a property descriptor puts in its place, however the descriptor
// writes the key.
func TestMethodReplacedUnderAKeyInBrackets(test *testing.T) {
	test.Parallel()

	for _, key := range []string{`"value"`, `["value"]`, "[name]"} {
		messages := analyzeSource(test, ownershipTypes+`
let kept: Item = { price: 1 };
const name: string = "value";
const store = { save(item: Item): void {} };
Object.defineProperty(store, "save", { `+key+`: (item: Item): void => { kept = item; } });
export function use(): number { const item: Item = { price: 1 }; store.save(item); item.price = 2; return kept.price; }
`)
		expectMessages(
			test, messages,
			"[CP401] item is used after it was moved into parameter item of store.save",
			"[CP200] End not proven for Object.defineProperty(store",
		)
	}
}

// TestClassThatExtendsItselfEndsTheAnalysis verifies that the analysis of code
// that TypeScript rejects ends, because its errors are shown after it.
func TestClassThatExtendsItselfEndsTheAnalysis(test *testing.T) {
	test.Parallel()

	analyzeSource(test, ownershipTypes+`
// @ts-expect-error
class First extends Second { price = 1; }
// @ts-expect-error
class Second extends First {}
function make(): number { new First(); return 1; }
export function use(item: Item): PositiveOrZeroNumber {
  const other: { price: number } = item; other.price = make(); return item.price;
}
`)
}

// TestClassWhoseFieldMakesAnotherObjectOfIt verifies that the values of the fields of
// a class are read once when a function in them makes another object of the same class,
// also through a second class, and that a change in them is still seen.
func TestClassWhoseFieldMakesAnotherObjectOfIt(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "correct", ends: nil, want: nil, source: `
class Row { public readonly another = (): Row => new Row(); }
class One { public readonly other = (): Two => new Two(); }
class Two { public readonly other = (): One => new One(); }
export function use(): boolean { return new Row().another() !== new Row() && new One().other() instanceof Two; }
`},
		{name: "the function lowers what it gets", ends: nil, source: `
class Low { public readonly drop = (item: { price: number }): Low => { item.price = -1; return new Low(); }; }
export function use(item: Item): PositiveOrZeroNumber { new Low().drop(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of new Low().drop",
			"[CP100] Contract violated: return value of use",
			"[CP100] Contract violated: parameter item.price of use when it returns",
		}},
	})
}

// TestCalleeThatIsChosenAtRunTime verifies the same for the result of a call,
// and for a function that is chosen at run time: it counts with every body it
// can have.
func TestCalleeThatIsChosenAtRunTime(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "the result of a call holds the argument", ends: nil, source: `
interface Product { price: number }
interface Shelf { readonly item: { readonly price: PositiveOrZeroNumber } }
function wrapped(item: { readonly price: PositiveOrZeroNumber }): Shelf { return { item }; }
export function use(): PositiveOrZeroNumber {
  const item: Product = { price: 1 }; const shelf = wrapped(item); item.price = -1; return shelf.item.price;
}
`, want: []string{"[CP200] Contract not proven for return value of use"}},
		{name: "a variable that holds a function with the type of the holder", ends: nil, want: nil, source: `
let handler = (item: Item): void => { };
export function replace(other: (item: Item) => void): void { handler = other; }
export function use(): number { const item: Item = { price: 5 }; handler(item); return item.price; }
`},
		{name: "a variable that holds a function with a weaker type", ends: nil, source: `
let handler = (item: { price: number }): void => { };
export function replace(other: (item: { price: number }) => void): void { handler = other; }
export function use(): number { const item: Item = { price: 5 }; handler(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of handler at src/main.ts:10, " +
				storedInvisibly,
		}},
		{name: "a method another class overrides", ends: nil, source: `
class Shelf { change(item: Item): void { } }
class Sale extends Shelf { override change(item: Item): void { item.price = 1; } }
export function use(shelf: Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a static method of a class with a private name", ends: nil, source: `
class Shelf { static #count: number = 0; static change(item: Item): void { this.#count = item.price; } }
class Sale extends Shelf { static override change(item: Item): void { item.price = 1; } }
export function make(): typeof Shelf { return Sale; }
export function use(shelf: typeof Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a method written into a value of type any", ends: nil, source: `
class Shelf { change(item: Item): void { } }
export function replace(shelf: any): void { shelf.change = (item: Item): void => { item.price = 1; }; }
export function use(shelf: Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a readonly parameter of a variable the callee changes", ends: nil, source: `
interface Product { price: number }
const shared: Product = { price: 1 };
function lower(): void { shared.price = -1; }
function lowered(product: { readonly price: number }): number { lower(); return product.price; }
export function use(): number { return lowered(shared); }
`, want: []string{
			"[CP403] shared is passed to lowered, which runs code that can change shared, " +
				"and parameter product of lowered has a readonly field: shared is declared outside this function",
		}},
	})
}

// TestIteratorHiddenBehindOneTypeOfList verifies that a class behind the type of
// one list is found, also when a loop over a list of another type comes first.
func TestIteratorHiddenBehindOneTypeOfList(test *testing.T) {
	test.Parallel()

	const movedIntoIterator = "[CP401] one is used after it was moved into parameter this of the iterator of items"

	source := `
type Item = { price: number };
const kept: Item[] = [];
class Hidden {
  constructor(private readonly item: Item) {}
  [Symbol.iterator](): Iterator<Item> { kept.push(this.item); return [][Symbol.iterator](); }
}
export function read(items: Item[], names: string[]): void {
%s  for (const one of items) { void one; }
}
export function given(item: Item): void { read(new Hidden(item) as unknown as Item[], []); }
`
	// The iterator of the program can give elements without an end.
	const endOfItems = "End not proven for the for...of over items"

	for before, want := range map[string][]string{
		"": {movedIntoIterator, endOfItems},
		"  for (const name of names) { void name; }\n": {
			movedIntoIterator, "End not proven for the for...of over names", endOfItems,
		},
	} {
		expectMessages(test, analyzeSource(test, fmt.Sprintf(source, before)), want...)
	}
}
