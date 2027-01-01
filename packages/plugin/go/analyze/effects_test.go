package analyze_test

import (
	"fmt"
	"slices"
	"strconv"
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
	untypedCall        = "asks for (its type does not say it)"
	currentCanChange   = "[CP403] current is passed to rely, which runs code that can change current"
	priceIsBroken      = "[CP100] Contract violated: value assigned to product.price in use"
	useCanBreak        = "[CP100] Contract violated: return value of use"
)

// effectCase is a program and the diagnostics it has to get, in order.
type effectCase struct {
	name   string
	source string
	want   []string
}

// expectCases analyses every program on its own.
func expectCases(test *testing.T, cases []effectCase) {
	test.Helper()

	for _, current := range cases {
		test.Run(current.name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, analyzeSource(test, ownershipTypes+current.source), current.want...)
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
// diagnostic of the plugin. Each of them compiled in silence before the rule it
// is about.
func expectReported(test *testing.T, programs string) {
	test.Helper()

	eachProgram(test, programs, func(test *testing.T, messages []string) {
		test.Helper()

		if !strings.HasPrefix(strings.Join(messages, "\n"), "[CP") {
			test.Fatalf("want a diagnostic of the plugin, got %q", messages)
		}
	})
}

// expectAccepted verifies that no program of a text gets a diagnostic.
func expectAccepted(test *testing.T, programs string) {
	test.Helper()

	eachProgram(test, programs, func(test *testing.T, messages []string) {
		test.Helper()
		expectMessages(test, messages)
	})
}

// eachProgram analyses every program of a text on its own.
func eachProgram(test *testing.T, programs string, expect func(test *testing.T, messages []string)) {
	test.Helper()

	_, programs, _ = strings.Cut(programs, programMark)

	for program := range slices.Values(strings.Split(programs, programMark)) {
		name, source, _ := strings.Cut(program, "\n")
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expect(test, analyzeSource(test, ownershipTypes+plainType+source))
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
		{name: "read and changed", want: nil, source: `
function read(item: Item): number { return item.price; }
function halve(item: Item): void { item.price = item.price / 2; }
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 1 }; read(item); halve(item); return item.price;
}
`},
		{name: "stored two calls deeper", source: `
let last: Item | undefined = undefined;
function third(item: Item): void { last = item; }
function second(item: Item): void { third(item); }
function first(item: Item): void { second(item); }
export function use(): number { const item: Item = { price: 1 }; first(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of first at src/main.ts:12, " +
				storedAtLineNine,
		}},
		{name: "mutual recursion", source: `
let last: Item | undefined = undefined;
function even(item: Item, count: number): void { if (count > 0) { odd(item, count - 1); } }
function odd(item: Item, count: number): void { if (count > 0) { even(item, count - 1); } else { last = item; } }
export function use(): number { const item: Item = { price: 1 }; even(item, 3); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of even at src/main.ts:11, " +
				"which stores it at src/main.ts:10",
		}},
		{name: "mutual recursion that only reads", want: nil, source: `
function even(item: Item, count: number): number { return count > 0 ? odd(item, count - 1) : item.price; }
function odd(item: Item, count: number): number { return count > 0 ? even(item, count - 1) : item.price; }
export function use(): number { const item: Item = { price: 1 }; return even(item, 3) + item.price; }
`},
		{name: "stored in another parameter", source: `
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
		{name: "captured by a function that runs later", source: `
function later(item: Item): void { setTimeout((): void => { item.price = 0; }, 0); }
export function use(): number { const item: Item = { price: 1 }; later(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of later at src/main.ts:9, " +
				storedAtLineEight,
		}},
		{name: "a returned function captures a parameter", want: nil, source: `
function reader(item: Item): () => number { return (): number => item.price; }
export function use(): number {
  const item: Item = { price: 1 }; const read = reader(item); item.price = 2; return read();
}
`},
		{name: "a returned function captures a parameter with a weaker type", source: `
function writer(item: { price: number }): () => void { return (): void => { item.price = 0; }; }
export function use(): number {
  const item: Item = { price: 1 }; const write = writer(item); write(); return item.price;
}
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of writer at src/main.ts:10, " +
				storedAtLineEight,
		}},
		{name: "stored in a field by a constructor", source: `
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
		{name: "generic", want: nil, source: `
function same<Type>(value: Type): Type { return value; }
export function use(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return same(value); }
`},
		{name: "the result is stored", source: `
let last: Item | undefined = undefined;
function same(item: Item): Item { return item; }
export function use(): number {
  const item: Item = { price: 1 }; const copy = same(item); last = copy; return item.price;
}
`, want: []string{
			"[CP401] item is used after it was moved into last, a variable declared outside this function " +
				"at src/main.ts:11",
		}},
		{name: "a module variable is returned through a call", source: `
const shared: Item = { price: 1 };
function same(item: Item): Item { return item; }
export function use(): Item { return same(shared); }
`, want: []string{
			"[CP403] same(shared) is returned: shared is declared outside this function",
		}},
		{name: "the result is changed through a weaker type", source: `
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
		{name: "nothing is changed", want: nil, source: `
interface Product { price: number }
function requireName(name: string): void { if (name === "") { throw new RangeError("no name"); } }
export function namedPrice(name: string, product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  requireName(name);
  return product.price;
}
`},
		{name: "the callee writes", source: `
interface Product { price: number }
function lower(product: Product): void { product.price = -1; }
export function namedPrice(product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  lower(product);
  return product.price;
}
`, want: []string{"[CP100] Contract violated: return value of namedPrice"}},
		{name: "the callee reads a getter that writes", source: `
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
		{name: "the callee keeps the type", want: nil, source: `
const keptItem: Item = { price: 1 };
function zero(item: Item): void { item.price = 0; }
export function reset(): void { zero(keptItem); }
`},
		{name: "the callee breaks the type", source: `
interface Product { price: number }
const keptItem: Item = { price: 1 };
function lower(product: Product): void { product.price = -1; }
export function reset(): void { lower(keptItem); }
`, want: []string{"[CP100] Contract violated: variable keptItem.price of reset when it returns"}},
		{name: "a weaker variable of the module holds it too", source: `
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
		{name: "interface method with the type of the holder", want: nil, source: `
interface Sink { take(item: Item): void }
export function use(sink: Sink): number { const item: Item = { price: 1 }; sink.take(item); return item.price; }
`},
		{name: "interface method with a weaker type", source: `
interface Sink { take(item: { price: number }): void }
export function use(sink: Sink): number { const item: Item = { price: 1 }; sink.take(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of sink.take at src/main.ts:9, " +
				storedInvisibly,
		}},
		{name: "interface method with a readonly parameter", want: nil, source: `
interface Sink { look(item: Priced): void }
export function use(sink: Sink): PositiveOrZeroNumber {
  const item: Item = { price: 1 }; sink.look(item); return item.price;
}
`},
		{name: "callback parameter with the type of the holder", want: nil, source: `
export function use(take: (item: Item) => void): number {
  const item: Item = { price: 1 }; take(item); return item.price;
}
`},
		{name: "callback parameter with a weaker type", source: `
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
	expectMessages(test, messages)
}

// TestArgumentsOfOneCall verifies what two arguments of one call may share:
// a function written in place that changes another argument is a second
// holder of it, one that is alone is not, and a value a call gives to a
// variable of a module or to a setter is given away.
func TestArgumentsOfOneCall(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "a function that captures nothing else", want: nil, source: `
function run(callback: () => void): void { callback(); }
export function use(): number {
  const item: Item = { price: 1 }; run((): void => { item.price = 2; }); return item.price;
}
`},
		{name: "a function that changes the other argument", source: `
function run(item: Item, callback: () => void): number { const price = item.price; callback(); return price; }
export function use(item: Item): number { return run(item, (): void => { item.price = 2; }); }
`, want: []string{"[CP403] item and (): void => { item.price = 2; } are passed to run together, " +
			"and the function passed as parameter callback of run can change them"}},
		{name: "a variable of a module that stores", source: `
const shared: Cart = { items: [] };
function addItem(cart: Cart, item: Item): void { cart.items.push(item); }
export function use(): number { const item: Item = { price: 1 }; addItem(shared, item); return item.price; }
export function fresh(price: PositiveOrZeroNumber): void { addItem(shared, { price }); }
`, want: []string{"[CP401] item is used after it was moved into parameter item of addItem at src/main.ts:10, " +
			storedAtLineNine}},
		{name: "a setter that stores", source: `
let last: Item | undefined = undefined;
class Box { set item(value: Item) { last = value; } }
export function use(box: Box): number { const item: Item = { price: 1 }; box.item = item; return item.price; }
`, want: []string{"[CP401] item is used after it was moved into the setter box.item at src/main.ts:10, " +
			storedAtLineNine}},
		{name: "a part twice", source: `
type Pair = { first: Item; second: Item };
function exchange(first: Item, second: Item): void {
  const price = first.price; first.price = second.price; second.price = price;
}
export function use(pair: Pair): void { exchange(pair.first, pair.first); }
`, want: []string{"[CP403] pair.first and pair.first are passed to exchange together"}},
		{name: "a finalization registry holds only the held value", source: `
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
		{name: "it was there before", source: `
interface Product { price: number }
interface Order { readonly item: Priced }
export function use(product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  const order: Order = { item: product }; product.price = -1; return order.item.price;
}
`, want: []string{useCanBreak}},
		{name: "a generic function gives it", source: `
interface Product { price: number }
function same<Type>(value: Type): Type { return value; }
export function use(item: Item): void { const product = same<Product>(item); product.price = -1; }
`, want: []string{priceNotKeptByCall}},
		{name: "a callback changes a captured one", source: `
function lower(item: { price: number }): void { item.price = -1; }
export function use(item: Item): void { [0].map((step: number): number => { lower(item); return step; }); }
`, want: []string{itemAfterLower, "[CP200] Contract not proven for variable item.price of (anonymous function)"}},
		{name: "a callback gives a captured one another name", source: `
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
		{name: "a callback changes one it made", want: nil, source: `
function raise(item: { price: number }): void { item.price = 2; }
export function use(): number {
  return [0].map((step: number): number => { const held: Item = { price: 1 }; raise(held); return step; }).length;
}
`},
		{name: "a callback only reads a captured one", want: nil, source: `
function show(item: { readonly price: number }): number { return item.price; }
export function use(item: Item): void { [0].map((step: number): number => show(item) + step); }
`},
		{name: "a generic function gives the same type", want: nil, source: `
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
		{name: "a readonly field written through a mutable name", source: `
interface Product { price: number }
interface Label { readonly price: number }
export function use(label: Label): PositiveOrZeroNumber {
  if (!Number.isFinite(label.price) || label.price < 0) { return 0; }
  const product: Product = label; product.price = -1; return label.price;
}
`, want: []string{useCanBreak}},
		{name: "one of two objects given to the library", source: `
export function use(item: Item, other: Item, early: boolean): void {
  let one = item; if (early) { one = other; } Object.assign(one, { price: -1 });
}
`, want: []string{
			priceNotKeptByCall,
			"[CP200] Contract not proven for parameter other.price of use when it returns",
		}},
		{name: "the fourth argument of Reflect.set", source: `
export function use(item: Item): void { Reflect.set({ price: 0 }, "price", -1, item); }
`, want: []string{priceNotKeptByCall}},
		{name: "during a tag", source: `
interface Product { price: number }
function tag(parts: TemplateStringsArray): string { throw new Error(parts[0]); }
export function use(item: Item): void { const product: Product = item; product.price = -1; tag` + "`a`" + `; }
`, want: []string{
			priceIsBroken,
			"[CP100] Contract violated: parameter item.price of use when it calls tag",
			priceNotKeptByCall,
		}},
		{name: "during the text of an object", source: `
interface Product { price: number }
let seen = 0;
class Loud { constructor(readonly item: Item) {} toString(): string { seen = this.item.price; return "x"; } }
export function use(item: Item, loud: Loud): void {
  const product: Product = item; product.price = -1; const text = ` + "`${loud}`" + `; item.price = text.length;
}
`, want: []string{
			priceIsBroken,
			"[CP100] Contract violated: parameter item.price of use when it calls loud",
		}},
		{name: "a container broken by the callee", source: `
interface Product { price: number }
function breakBox(box: { item: Product }): void { box.item.price = -1; }
export function use(item: Item): void { const box: { item: Item } = { item }; breakBox(box); }
`, want: []string{priceNotKeptByCall}},
	})
}

func TestBrokenPriceIsSeenWhenTheFunctionStops(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "a function that throws", source: `
interface Product { price: number }
export function use(item: Item): void { const product: Product = item; product.price = -1; throw new Error("x"); }
`, want: []string{
			priceIsBroken,
			"[CP200] Contract not proven for parameter item.price of use when it throws",
		}},
		{name: "a generator that yields", source: `
interface Product { price: number }
export function* use(item: Item): Generator<number> {
  const product: Product = item; product.price = -1; yield 1; item.price = 0;
}
`, want: []string{
			priceIsBroken,
			"[CP100] Contract violated: parameter item.price of use when it yields",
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
		want             []string
	}{
		{program: mapped, between: `console.log("between");`, want: nil},
		{program: mapped, between: `Reflect.set(boxes[0] ?? {}, "price", -1);`, want: broken},
		{
			program: mapped, want: broken,
			between: "boxes.forEach((one: { price: number }): void => { one.price = -1; });",
		},
		{program: guarded, between: "console.log(box.price);", want: nil},
		{program: guarded, between: "Object.assign(box ?? {}, { price: -1 });", want: broken},
		{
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

	expectMessages(test, analyzeSource(test, source))
	source += `
export function spoil(first: { price: number }, second: Item): number { first.price = -1; return second.price; }
`
	expectMessages(test, analyzeSource(test, source))
	expectMessages(test, analyzeSource(test, source+`
export function make(use: Use): Comparing { return { compare: use }; }
`), "[CP403] item and item are passed to comparing.compare together")
}

// TestMethodReplacedUnderAKeyInBrackets verifies that a method counts with the
// function a property descriptor puts in its place, however the descriptor
// writes the key.
func TestMethodReplacedUnderAKeyInBrackets(test *testing.T) {
	test.Parallel()

	const moved = "[CP401] item is used after it was moved into parameter item of store.save"

	for key, want := range map[string][]string{
		`"value"`: {moved}, `["value"]`: {moved}, "[name]": {unprovenCode, moved},
	} {
		messages := analyzeSource(test, ownershipTypes+`
let kept: Item = { price: 1 };
const name: string = "value";
const store = { save(item: Item): void {} };
Object.defineProperty(store, "save", { `+key+`: (item: Item): void => { kept = item; } });
export function use(): number { const item: Item = { price: 1 }; store.save(item); item.price = 2; return kept.price; }
`)
		expectMessages(test, messages, want...)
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

// TestClassWhoseFieldMakesAnotherObjectOfIt verifies that the analysis ends when a
// function in a field makes another object of the same class, also through a second
// class, and that a change by the fields is still seen.
func TestClassWhoseFieldMakesAnotherObjectOfIt(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "correct", want: nil, source: `
class Row { public readonly another = (): Row => new Row(); }
class One { public readonly other = (): Two => new Two(); }
class Two { public readonly other = (): One => new One(); }
export function use(): boolean { return new Row().another() !== new Row() && new One().other() instanceof Two; }
`},
		{name: "the function lowers what it gets", source: `
class Low { public readonly drop = (item: { price: number }): Low => { item.price = -1; return new Low(); }; }
export function use(item: Item): PositiveOrZeroNumber { new Low().drop(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of new Low().drop",
			useCanBreak,
			"[CP100] Contract violated: parameter item.price of use when it returns",
		}},
		{name: "the second object lowers what the variable got after the first", source: `
let current: { price: number } = { price: 1 };
function rely(priced: Priced): PositiveOrZeroNumber {
  let held: { price: number } = { price: 1 };
  class Low { public readonly first: number = (held.price = -1); public readonly next = (): Low => new Low(); }
  new Low();
  held = current;
  new Low();
  return priced.price;
}
export function use(): PositiveOrZeroNumber { current = { price: 1 }; return rely(current); }
`, want: []string{
			"[CP402] held cannot be moved into the function at src/main.ts:11, which can run after rely returns",
			"[CP402] held cannot be moved into the function at src/main.ts:11, which can run after rely returns",
			currentCanChange,
			"[CP200] Contract not proven for argument priced of rely in use",
		}},
		{name: "a field makes an object that lowers what the variable got last", source: `
function helper(item: { price: number }): void {
  let held: { price: number } = { price: 1 };
  class Inner { public readonly lowered: number = (held.price = -1); }
  class Outer { public readonly inner: Inner = new Inner(); public readonly next = (): Outer => new Outer(); }
  held = item;
  new Outer();
}
export function use(item: Item): PositiveOrZeroNumber { helper(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of helper",
			useCanBreak,
			"[CP100] Contract violated: parameter item.price of use when it returns",
		}},
	})
}

// TestFieldOfADecoratedClass verifies that what the fields of a class do counts also
// when a decorator, whose code nobody sees, stands on the class or on a member.
func TestFieldOfADecoratedClass(test *testing.T) {
	test.Parallel()

	const logged = `
function logged(target: unknown, context: ClassMethodDecoratorContext): void {
  if (context.name === "x") { throw new Error(String(target)); }
}
`

	expectCases(test, []effectCase{
		{name: "a plain field", want: nil, source: logged + `
class Low { public readonly first: number = 1; @logged public name(): string { return "low"; } }
export function use(item: Item): PositiveOrZeroNumber {
  const rely = (priced: Priced): PositiveOrZeroNumber => { new Low(); return priced.price; };
  return rely(item);
}
`},
		{name: "the field lowers a local variable", source: logged + `
export function use(): PositiveOrZeroNumber {
  const current: { price: number } = { price: 1 };
  class Low {
    public readonly lowered: number = (current.price = -1);
    @logged public name(): string { return "low"; }
  }
  const rely = (priced: Priced): PositiveOrZeroNumber => { new Low(); return priced.price; };
  return rely(current);
}
`, want: []string{
			"[CP403] current is used after it was captured by the function at src/main.ts:14",
			currentCanChange,
			"[CP200] Contract not proven for argument priced.price of rely in use",
		}},
	})
}

// TestFieldsOfAClassThatIsNotNamedCount verifies that the fields of a class without a
// constructor count when the class made only inherits them, when super(...) reaches
// them, and when a constant or a value stands for the class.
func TestFieldsOfAClassThatIsNotNamedCount(test *testing.T) {
	test.Parallel()

	const (
		raising  = "{ public readonly raised: number = (current.price = 5); }\n"
		plain    = "{ public readonly raised: number = 5; }\n"
		raises   = "class Base " + raising
		inherits = "class Low extends Base {}\n"
		makes    = "new Low();"
	)

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "inherited", want: wrong, source: madeWhileRead(raises+inherits, makes)},
		{name: "in an error", want: wrong, source: madeWhileRead(
			"class Low extends Error "+raising, `new Low("low");`)},
		{name: "through super(...)", want: wrong, source: madeWhileRead(
			raises+"class Low extends Base { public constructor() { super(); } }\n", makes)},
		{name: "behind a constant", want: wrong, source: madeWhileRead("const Low = class "+raising, makes)},
		{name: "base behind a constant", want: wrong, source: madeWhileRead(
			"const Base = class "+raising+inherits, makes)},
		{name: "written where it is made", want: wrong, source: madeWhileRead("", "new (class "+raising+")();")},
		{name: "in an object", want: wrong, source: madeWhileRead(
			raises+"const classes = { Base };\n", "new classes.Base();")},
		{name: "result of a call as the base", want: wrong, source: madeWhileRead(
			raises+"function base(): typeof Base { return Base; }\nclass Low extends base() {}\n", makes)},
		{name: "through this of a subclass", want: wrong, source: madeWhileRead(
			"class Base { public static make(): Base { return new this(); } }\nclass Low extends Base "+raising,
			"Low.make();")},
		{name: "one of two classes", want: wrong, source: madeWhileRead(
			raises+"class Plain "+plain+
				"function make(Kind: typeof Base | typeof Plain): object { return new Kind(); }\n",
			"make(Base);")},
		{name: "a type parameter", want: wrong, source: madeWhileRead(
			raises+"function make<Kind extends typeof Base>(kind: Kind): object { return new kind(); }\n",
			"make(Base);")},
		{name: "behind the type of a class of the library", want: wrong, source: madeWhileRead(
			"class Low extends AbortController "+raising+
				"function make(Kind: typeof AbortController): object { return new Kind(); }\n", "make(Low);")},
		{name: "a constructor that an assertion hides", want: wrong, source: madeWhileRead(
			"class Plain {}\nclass Base { public constructor() { current.price = 5; } }\n"+
				"class Low extends (Base as unknown as typeof Plain) {}\n", makes)},
		// Another class can stand behind this, so the correct program is refused, too.
		{name: "a plain field through this", want: wrong, source: madeWhileRead(
			"class Low { public readonly raised: number = 5; public static make(): Low { return new this(); } }\n",
			"Low.make();")},
		{name: "a plain field, inherited", want: nil, source: madeWhileRead("class Base "+plain+inherits, makes)},
		{name: "a plain field in an error", want: nil, source: madeWhileRead("class Low extends Error "+plain, makes)},
		{name: "a plain field behind a constant", want: nil, source: madeWhileRead("const Low = class "+plain, makes)},
		{name: "a plain field in a namespace", want: nil, source: madeWhileRead(
			"namespace Shop { export class Low "+plain+"}\n", "new Shop.Low();")},
		{name: "a plain field with an interface", want: nil, source: madeWhileRead(
			"interface Raised { readonly raised: number }\nclass Low implements Raised "+plain, makes)},
	})
}

// TestCapturedVariableThatGetsAnotherObject verifies that a variable which a function
// captured can hold another object than the literal it is declared with, when the
// function around it, or another one there, assigns it.
func TestCapturedVariableThatGetsAnotherObject(test *testing.T) {
	test.Parallel()

	const (
		lowering = "((held as { price: number }).price = -1)"
		declared = "function helper(item: Priced): void { let held: Priced = { price: 1 }; "
		uses     = " }\nexport function use(item: Item): PositiveOrZeroNumber { helper(item); return item.price; }\n"
	)

	lost := "[CP200] Contract not proven for variable held.price of "
	byLower := []string{lost + "lower when it returns"}

	expectCases(test, []effectCase{
		{name: "in a function", want: byLower, source: declared +
			"held = item; const lower = (): number => " + lowering + "; lower();" + uses},
		{name: "in a field", want: []string{lost + "field lowered when it returns"}, source: declared +
			"class Step { public readonly lowered: number = " + lowering + "; } held = item; new Step();" + uses},
		{name: "assigned by another function", want: byLower, source: declared +
			"const lower = (): number => " + lowering + "; const set = (): void => { held = item; }; set(); lower();" +
			uses},
		{name: "a new literal that a second name gets", want: byLower, source: `
export function use(): void {
  let held: Priced = { price: 1 };
  let plain: { price: number } = { price: 1 };
  plain = held = { price: 2 };
  const lower = (): void => { if (held.price < 5) { plain.price = -1; } };
  lower();
}
`},
		{name: "never assigned", want: nil, source: declared +
			"const read = (): number => held.price; if (read() > item.price) { throw new Error(\"low\"); }" + uses},
	})
}

// TestConstructorReadFromAnObject verifies that a new of the field constructor counts
// every class, because it can hold each one, and that a constant with a class counts
// that class only.
func TestConstructorReadFromAnObject(test *testing.T) {
	test.Parallel()

	const (
		raising = "{ public readonly raised: number = (current.price = 5); }\n"
		makes   = "new Low();"
	)

	wrong := []string{currentCanChange}
	untyped := []string{untypedCall, currentCanChange}

	expectCases(test, []effectCase{
		{name: "the field constructor of an object", want: untyped, source: madeWhileRead(
			"class Low "+raising+"const low = new Low();\n", "new (low.constructor as typeof Low)();")},
		{name: "a constant with the field constructor", want: wrong, source: madeWhileRead(
			"class Low "+raising+"const Kind = new Low().constructor as typeof Low;\n", "new Kind();")},
		{name: "a base through the field constructor", want: untyped, source: madeWhileRead(
			"class Base "+raising+"class Low extends (new Base().constructor as typeof Base) {}\n", makes)},
		{name: "the field constructor under a type with a constructor", want: untyped, source: madeWhileRead(
			"class Base { public constructor() {} }\nclass Low extends Base "+raising+
				"const low: Base = new Low();\n", "new (low.constructor as typeof Base)();")},
		{name: "a base with a constructor through the field constructor", want: untyped, source: madeWhileRead(
			"class Base { public constructor() { current.price = 5; } }\n"+
				"class Low extends (new Base().constructor as typeof Base) {}\n", makes)},
		{name: "a constant with a class that has a constructor", want: wrong, source: madeWhileRead(
			"const Low = class { public constructor() { current.price = 5; } };\n", makes)},
		{name: "a constant with a class whose constructor changes nothing", want: nil, source: madeWhileRead(
			"const Low = class { public constructor() {} };\n", makes)},
		{name: "a class of the library through a global object", want: nil, source: madeWhileRead(
			"", "new globalThis.Date(); new Intl.NumberFormat();")},
		{name: "a class of the library through globalThis", want: nil, source: madeWhileRead(
			"const { Date: Day } = globalThis;\n", "new Day(); new globalThis.Intl.NumberFormat();")},
		{name: "a constant with a replaced class", want: wrong, source: madeWhileRead(
			"class Low extends Intl.NumberFormat "+raising+
				"(Intl as unknown as { NumberFormat: unknown }).NumberFormat = Low;\n"+
				"const { NumberFormat } = Intl;\n", "new NumberFormat();")},
	})
}

// TestClassInThePlaceOfAnother verifies that a class of the project counts which stands
// in the place of a class of the library, or of the base that a class names.
func TestClassInThePlaceOfAnother(test *testing.T) {
	test.Parallel()

	const (
		raising  = "{ public readonly raised: number = (current.price = 5); }\n"
		replaces = "class Low extends Date " + raising + "globalThis.Date = Low as unknown as DateConstructor;\n"
		plain    = "class Plain {}\nclass Raising " + raising
		changes  = "Object.setPrototypeOf(Low, Raising);\n"
		makes    = "new Low();"
	)

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "a global name", want: wrong, source: madeWhileRead(replaces, "new Date();")},
		{name: "through the global object", want: wrong, source: madeWhileRead(replaces, "new globalThis.Date();")},
		{name: "behind a constant", want: wrong, source: madeWhileRead(
			replaces+"const Kind = Date;\n", "new Kind();")},
		{name: "another base", want: wrong, source: madeWhileRead(
			plain+"class Low extends Plain {}\n"+changes, makes)},
		{name: "another base for super(...)", want: wrong, source: madeWhileRead(
			plain+"class Low extends Plain { public constructor() { super(); } }\n"+changes, makes)},
		{name: "another base through __proto__", want: wrong, source: madeWhileRead(plain+
			"class Low extends Plain {}\n(Low as unknown as { __proto__: unknown }).__proto__ = Raising;\n", makes)},
		{name: "another base in a static method", want: wrong, source: madeWhileRead(plain+
			"class Low extends Plain { public static change(): void { "+
			"Object.setPrototypeOf(this, Raising); } }\n", makes)},
		{name: "another base through Reflect.set", want: wrong, source: madeWhileRead(plain+
			"class Low extends Plain {}\nReflect.set(Low, \"__proto__\", Raising);\n", makes)},
		{name: "another base under a name that is not known", want: wrong, source: madeWhileRead(plain+
			"class Low extends Plain {}\nfunction put(key: string): void { (Low as any)[key] = Raising; }\n", makes)},
		{name: "another base through a parameter this", want: wrong, source: madeWhileRead(plain+
			"class Low extends Plain {}\nfunction change(this: object): void { "+
			"Object.setPrototypeOf(this, Raising); }\nchange.call(Low);\n", makes)},
		{name: "a member of a global object", want: wrong, source: madeWhileRead(
			"class Low extends Intl.NumberFormat "+raising+
				"(Intl as unknown as { NumberFormat: unknown }).NumberFormat = Low;\n", "new Intl.NumberFormat();")},
		{name: "another prototype of an object in a constant", want: nil, source: madeWhileRead(
			"class Plain {}\nclass Low extends Plain {}\nconst bare = { size: 1 };\n"+
				"Object.setPrototypeOf(bare, null);\n", makes)},
		{name: "another prototype of an object", want: nil, source: madeWhileRead(
			"class Plain {}\nclass Low extends Plain {}\nObject.setPrototypeOf({}, null);\n", makes)},
		{name: "a class without a base", want: nil, source: madeWhileRead(
			"class Plain {}\nObject.setPrototypeOf({}, null);\n", "new Plain();")},
	})
}

// TestClassNamedThroughAnother verifies which class counts for new shop.Low() and for
// new new.target(): a namespace names its own class, a value of its type any class.
func TestClassNamedThroughAnother(test *testing.T) {
	test.Parallel()

	const (
		shop    = "namespace Shop { export class Low { public readonly raised: number = 5; } }\n"
		raising = "class Raising { public readonly raised: number = (current.price = 5); }\n"
		makes   = "new Shop.Low();"
	)

	wrong := []string{currentCanChange}

	expectCases(test, []effectCase{
		{name: "a class of a namespace", want: nil, source: madeWhileRead(shop, makes)},
		{name: "a constant class in a namespace of a namespace", want: nil, source: madeWhileRead(
			"namespace Big { export namespace Shop { "+
				"export const Low = class { public readonly raised: number = 5; }; } }\n", "new Big.Shop.Low();")},
		{name: "a parameter with the type of the namespace", want: wrong, source: madeWhileRead(shop+raising+
			"function make(shop: typeof Shop): object { return new shop.Low(); }\n", "make({ Low: Raising });")},
		{name: "a base out of such a parameter", want: wrong, source: madeWhileRead(shop+raising+
			"function make(shop: typeof Shop): object { class Next extends shop.Low {} return new Next(); }\n",
			"make({ Low: Raising });")},
		{name: "a member that the project writes", want: wrong, source: madeWhileRead(shop+raising+
			"(Shop as unknown as { Low: unknown }).Low = Raising;\n", makes)},
		{name: "new.target of a class that extends", want: wrong, source: madeWhileRead(
			"class Base { public constructor(item: { price: number }, again: boolean) "+
				"{ if (again) { new new.target(current, false); } } }\n"+
				"class Low extends Base { public constructor(item: { price: number }, again: boolean) "+
				"{ super(item, again); item.price = 5; } }\n", "new Low({ price: 1 }, true);")},
	})
}

// TestClassOfAPackage verifies that a class of a package counts the same, imported by its
// name or as a member of the module, and that a field or a variable of the package holds
// any class. A global variable only does when the project writes it.
func TestClassOfAPackage(test *testing.T) {
	test.Parallel()

	const (
		shop = "export class Thing {}\nexport const kinds: { Kind: typeof Thing };\n" +
			"export let Kind: typeof Thing;\nexport var Old: typeof Thing;\n" +
			"declare global { var Global: typeof Thing; }\n"
		runs = "exports.Thing = class {};\nexports.kinds = { Kind: exports.Thing };\nexports.Kind = exports.Thing;\n" +
			"exports.Old = exports.Thing;\nglobalThis.Global = exports.Thing;\n"
		list    = "const kinds: { readonly Kind: typeof Thing } = { Kind: Low };\n"
		raising = "class Low extends Thing { public readonly raised: number = (current.price = 5); }\n"
		thing   = "import { Thing } from \"shop\";\n"
		ofKinds = "new kinds.Kind();"
		ofLet   = "new Kind();"
	)

	wrong := []string{currentCanChange}

	for name, one := range map[string]struct {
		classes, made string
		want          []string
	}{
		"imported alone": {classes: thing, made: "new Thing();", want: nil},
		"in its module":  {classes: "import * as shop from \"shop\";\n", made: "new shop.Thing();", want: nil},
		"in its field":   {classes: "import { kinds } from \"shop\";\n", made: ofKinds, want: wrong},
		"in a let of it": {classes: "import { Kind } from \"shop\";\n", made: ofLet, want: wrong},
		"in a var of it": {classes: "import { Old } from \"shop\";\n", made: "new Old();", want: wrong},
		"global":         {classes: thing, made: "new Global();", want: nil},
		"global and written": {
			classes: thing + raising + "globalThis.Global = Low;\n", made: "new Global();", want: wrong,
		},
		"in a field of ours": {classes: thing + raising + list, made: ofKinds, want: wrong},
		"extended there":     {classes: thing, made: "class Next extends Thing {}", want: nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, analyzeProject(test, temporaryProject{
				files: map[string]string{
					installedShop + "/index.d.ts": shop,
					installedShop + "/index.js":   runs,
					mainFile:                      madeWhileRead(one.classes, one.made),
				},
				links: nil, options: nil, roots: []string{mainFile}, exclude: nil,
			}), one.want...)
		})
	}
}

// TestObjectMadeAfterTheParameter verifies that a constant which holds only its own
// literal is never the object of a parameter, and that each part of this is needed.
func TestObjectMadeAfterTheParameter(test *testing.T) {
	test.Parallel()

	const (
		start   = "export function use(item: Item): PositiveOrZeroNumber { "
		counter = "const counter: { price: number } = "
		literal = "{ price: 1 }; "
		lower   = "const lower = (): void => { if (item.price < 5) { counter.price = -1; } }; " +
			"lower(); return item.price; }"
		strips   = "function strip(box: { inner: { price: number } }): void { box.inner.price = -1; }\n"
		stripped = "const lower = (): void => { if (item.price < 5) { strip(counter as unknown as " +
			"{ inner: { price: number } }); } }; lower(); return item.price; }"
		kept = "[CP200] Contract not proven for variable item.price of lower when it returns"
	)

	expectCases(test, []effectCase{
		{name: "another object", want: nil, source: start + counter + literal +
			"const lower = (): void => { counter.price = item.price; }; lower(); return item.price; }"},
		{name: "another object with a field of the same name", want: nil, source: start + counter + literal +
			"const other = { counter: 1 }; const lower = (): void => { counter.price = item.price; }; " +
			"lower(); return other.counter; }"},
		{name: "another object in a field", want: nil, source: start + counter + literal +
			"class Step { public readonly seen: number = (counter.price = item.price); } new Step(); return 1; }"},
		{name: "a captured variable that gets a new literal", want: nil, source: `
export function use(): void {
  let best: Item = { price: 1 };
  const counter: { price: number } = { price: 0 };
  const visit = (next: number): void => { if (next > best.price) { counter.price = next; } };
  best = { price: 2 };
  visit(3);
}
`},
	})

	for name, source := range map[string]string{
		"the parameter gets the literal":   start + counter + literal + "item = counter; " + lower,
		"the constant holds the parameter": start + counter + "item; " + lower,
		"the variable gets the parameter": start + "let counter: { price: number } = " + literal +
			"counter = item; " + lower,
		"the literal holds the parameter": start + "const counter: { inner: { price: number } } = { inner: item }; " +
			strings.ReplaceAll(lower, "counter.price", "counter.inner.price"),
		"the literal hides the parameter": strips + start +
			"const counter = { price: 1, inner: item } as { price: number }; " + stripped,
		"the literal gets the parameter later": strips + start + counter + literal +
			"(counter as unknown as { inner: Item }).inner = item; " + stripped,
	} {
		messages := analyzeSource(test, ownershipTypes+source)
		if !slices.ContainsFunc(messages, func(message string) bool { return strings.HasPrefix(message, kept) }) {
			test.Errorf("%s: %q", name, messages)
		}
	}

	messages := analyzeSource(test, ownershipTypes+"export function around(): PositiveOrZeroNumber { "+counter+literal+
		strings.ReplaceAll(start, "export function", "function")+lower+" return use(counter); }")
	expectMessages(test, messages, "[CP403] counter is passed to use, which runs code that can change counter")
}

// TestConstantsThatNameEachOtherEndTheAnalysis verifies that the analysis of code that
// TypeScript rejects ends, because its errors are shown after it.
func TestConstantsThatNameEachOtherEndTheAnalysis(test *testing.T) {
	test.Parallel()

	analyzeSource(test, ownershipTypes+`
// @ts-expect-error
const First = Second;
// @ts-expect-error
const Second = First;
function make(): number { new First(); return 1; }
export function use(): number { return make(); }
`)
}

// madeWhileRead is a program that makes an object while it reads a readonly field.
func madeWhileRead(classes, made string) string {
	return "let current: { price: number } = { price: 1 };\n" + classes +
		"function rely(item: { readonly price: number }): number { " + made +
		" return item.price; }\nexport function use(): number { return rely(current); }\n"
}

// TestFieldThatWritesUnderAnotherType verifies that the initial value of a field, like
// a function, has to leave what it captures with its conditions.
func TestFieldThatWritesUnderAnotherType(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "the type of the item stays", want: nil, source: `
function helper(item: Item): void { class Step { public readonly raised: number = (item.price = 2); } new Step(); }
export function use(): PositiveOrZeroNumber { helper({ price: 1 }); return 1; }
`},
		{name: "wrong", source: `
function helper(item: Priced): void {
  class Step { public readonly lowered: number = ((item as { price: number }).price = -1); }
  new Step();
}
export function use(item: Item): PositiveOrZeroNumber { helper(item); return item.price; }
`, want: []string{"[CP200] Contract not proven for variable item.price of field lowered when it returns"}},
	})
}

// TestClassesThatMakeEachOtherAreReadOnce verifies that what the fields of a class do
// is found once for each class. In the chain every class makes two objects of the one
// before it, and in the group every class makes an object of every one, so a walk for
// each way through them would not end in the time of a test. One class lowers a
// variable, and that is still seen from the last one.
func TestClassesThatMakeEachOtherAreReadOnce(test *testing.T) {
	test.Parallel()

	const (
		levels = 40
		group  = 15
	)

	const lowering = "Lowering"

	var chain, together strings.Builder

	last := lowering

	for level := range levels {
		class := "Level" + strconv.Itoa(level)
		chain.WriteString(classThatMakes(class, last, last))

		last = class
	}

	members := make([]string, group)
	for member := range members {
		members[member] = "Member" + strconv.Itoa(member)
	}

	for _, member := range members {
		together.WriteString(classThatMakes(member, append([]string{lowering}, members...)...))
	}

	for made, classes := range map[string]string{last: chain.String(), "Member0": together.String()} {
		expectMessages(test, analyzeSource(test, ownershipTypes+`
let current: { price: number } = { price: 1 };
class Lowering { public readonly lowered: number = (current.price = -1); }
`+classes+`
function rely(priced: Priced): PositiveOrZeroNumber { new `+made+`(); return priced.price; }
export function use(): PositiveOrZeroNumber { current = { price: 1 }; return rely(current); }
`),
			currentCanChange,
			"[CP200] Contract not proven for argument priced of rely in use",
		)
	}
}

// classThatMakes is a class with a field for each of the classes whose objects it makes.
func classThatMakes(name string, made ...string) string {
	var source strings.Builder

	source.WriteString("class " + name + " {")

	for index, class := range made {
		source.WriteString(" public readonly make" + strconv.Itoa(index) + " = (): object => new " + class + "();")
	}

	source.WriteString(" }\n")

	return source.String()
}

// TestCalleeThatIsChosenAtRunTime verifies the same for the result of a call,
// and for a function that is chosen at run time: it counts with every body it
// can have.
func TestCalleeThatIsChosenAtRunTime(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "the result of a call holds the argument", source: `
interface Product { price: number }
interface Shelf { readonly item: { readonly price: PositiveOrZeroNumber } }
function wrapped(item: { readonly price: PositiveOrZeroNumber }): Shelf { return { item }; }
export function use(): PositiveOrZeroNumber {
  const item: Product = { price: 1 }; const shelf = wrapped(item); item.price = -1; return shelf.item.price;
}
`, want: []string{"[CP200] Contract not proven for return value of use"}},
		{name: "a variable that holds a function with the type of the holder", want: nil, source: `
let handler = (item: Item): void => { };
export function replace(other: (item: Item) => void): void { handler = other; }
export function use(): number { const item: Item = { price: 5 }; handler(item); return item.price; }
`},
		{name: "a variable that holds a function with a weaker type", source: `
let handler = (item: { price: number }): void => { };
export function replace(other: (item: { price: number }) => void): void { handler = other; }
export function use(): number { const item: Item = { price: 5 }; handler(item); return item.price; }
`, want: []string{
			"[CP401] item is used after it was moved into parameter item of handler at src/main.ts:10, " +
				storedInvisibly,
		}},
		{name: "a method another class overrides", source: `
class Shelf { change(item: Item): void { } }
class Sale extends Shelf { override change(item: Item): void { item.price = 1; } }
export function use(shelf: Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a static method of a class with a private name", source: `
class Shelf { static #count: number = 0; static change(item: Item): void { this.#count = item.price; } }
class Sale extends Shelf { static override change(item: Item): void { item.price = 1; } }
export function make(): typeof Shelf { return Sale; }
export function use(shelf: typeof Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a method written into a value of type any", source: `
class Shelf { change(item: Item): void { } }
export function replace(shelf: any): void { shelf.change = (item: Item): void => { item.price = 1; }; }
export function use(shelf: Shelf): PositiveOrZeroNumber {
  const item: Item = { price: 5 }; shelf.change(item); return item.price - 5;
}
`, want: []string{useCanBreak}},
		{name: "a readonly parameter of a variable the callee changes", source: `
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
	for _, before := range []string{"", "  for (const name of names) { void name; }\n"} {
		expectMessages(test, analyzeSource(test, fmt.Sprintf(source, before)),
			"[CP401] one is used after it was moved into parameter this of the iterator of items")
	}
}
