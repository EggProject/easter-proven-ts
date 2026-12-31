package analyze_test

import (
	"strings"
	"testing"
)

// lookupSource declares a project function whose promise resolves to a
// PositiveOrZeroNumber, which the other test sources await.
const lookupSource = `
async function lookupPrice(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> { return price; }
`

// firstDiagnostic is the position of the first diagnostic of a test source.
const firstDiagnostic = 0

// TestAwaitGivesTheResolvedTypeOfTheCallee verifies that the value of await
// of a project call is a value of the callee's declared resolved type: the
// guarded result is proven, the unguarded one is disproved with the callee's
// contract among the hypotheses.
func TestAwaitGivesTheResolvedTypeOfTheCallee(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, lookupSource+`
export async function discounted(
  price: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): Promise<PositiveOrZeroNumber> {
  const current = await lookupPrice(price);
  return discount >= current ? 0 : current - discount;
}
export async function wrong(
  price: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): Promise<PositiveOrZeroNumber> {
  const current = await lookupPrice(price);
  return current - discount;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")

	if !strings.Contains(messages[firstDiagnostic], "lookupPrice(...): PositiveOrZeroNumber") {
		test.Errorf("the hypotheses do not name the resolved type of lookupPrice:\n%s", messages[firstDiagnostic])
	}
}

// TestModelledPromiseFormsAreProven verifies Promise.resolve, Promise.all
// over an array literal, then with a callback written in place, the return
// of a project promise from an async function, a function that is not async
// and an object resolved field by field.
func TestModelledPromiseFormsAreProven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, lookupSource+`
type Item = { readonly price: PositiveOrZeroNumber };
export function resolved(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> { return Promise.resolve(price); }
export async function forwarded(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return lookupPrice(price);
}
export async function both(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const prices = await Promise.all([lookupPrice(first), lookupPrice(second)]);
  return prices[0] < prices[1] ? prices[0] : prices[1];
}
export async function halved(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return await lookupPrice(price).then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value / 2);
}
export const item = async (price: PositiveOrZeroNumber): Promise<Item> => ({ price: await lookupPrice(price) });
export async function plain(value: number): Promise<PositiveOrZeroNumber> {
  const awaited = await value;
  return awaited >= 0 && awaited < Infinity ? awaited : 0;
}
`)
	expectMessages(test, messages)
}

// TestUnmodelledPromiseFormsAreUnproven verifies that a promise the prover
// does not model gives CP200: catch, the Promise constructor, Promise.all
// over an array that is not written in place, a promise from a callee whose
// resolved type has no contract, and one that a chain can skip.
func TestUnmodelledPromiseFormsAreUnproven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, lookupSource+`
export async function recovered(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return lookupPrice(price).catch((): PositiveOrZeroNumber => 0);
}
export function constructed(price: number): Promise<PositiveOrZeroNumber> {
  return new Promise((resolve: (value: number) => void): void => { resolve(price); });
}
export async function listed(prices: readonly PositiveOrZeroNumber[]): Promise<PositiveOrZeroNumber> {
  const all = await Promise.all(
    prices.map((price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> => lookupPrice(price)),
  );
  return all.length > 0 ? all[0] : 0;
}
export async function unguarded(read: () => Promise<number>): Promise<PositiveOrZeroNumber> { return read(); }
export async function skipped(price?: Promise<number>): Promise<PositiveOrZeroNumber> {
  const result = await price?.then((value: number): PositiveOrZeroNumber => 1);
  return result === undefined ? -1 : result;
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for return value of recovered",
		"[CP200] Contract not proven for return value of constructed",
		"[CP200] Contract not proven for return value of listed",
		"[CP200] Contract not proven for return value of unguarded",
		"[CP200] Contract not proven for return value of skipped",
	)
}

// TestReturnedPromiseIsCheckedWhenItResolves verifies that the value a
// returned promise resolves to is checked: every return of a function that
// declares Promise<Type> goes through the checkResolved helper, also an
// expression body, and the helper is emitted only when a module needs it.
func TestReturnedPromiseIsCheckedWhenItResolves(test *testing.T) {
	test.Parallel()

	text := emittedModule(test, lookupSource+`
export const forwarded = (price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> => lookupPrice(price);
`)

	for _, want := range []string{
		`_checkResolved((price), __easterProvenTs_`,
		`"lookupPrice return value"`,
		`_checkResolved((lookupPrice(price)), __easterProvenTs_`,
		`"forwarded return value"`,
		`(await value, check, path, location)`,
	} {
		if !strings.Contains(text, want) {
			test.Errorf("emitted module does not contain %q:\n%s", want, text)
		}
	}

	plain := emittedModule(test, `
export function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return value / 2; }
`)
	if strings.Contains(plain, "_checkResolved") {
		test.Errorf("a module without a Promise result has the checkResolved helper:\n%s", plain)
	}
}

// TestParameterUsedAfterAnAwaitIsHeldUntilThePromiseSettles verifies that the
// part of an async function after an await still holds the arguments it uses,
// also through an alias and in a later iteration of a loop: the caller may
// use them again only after it awaited the call. An argument used only
// before the first await and a deeply readonly one that is not changed are
// free at once.
func TestParameterUsedAfterAnAwaitIsHeldUntilThePromiseSettles(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
async function pause(): Promise<void> { return undefined; }
export async function borrowed(cart: Cart): Promise<void> { await pause(); cart.items.splice(0); }
export async function aliased(cart: Cart): Promise<void> {
  const alias = await Promise.resolve(cart);
  alias.items.splice(0);
}
export async function looped(cart: Cart, count: number): Promise<void> {
  for (let index = 0; index < count; index++) { cart.items.splice(0); await pause(); }
}
export class Basket {
  items: Item[] = [];
  async clear(): Promise<void> { await pause(); this.items.splice(0); }
}
export async function handedBack(cart: Cart): Promise<Cart> { await pause(); cart.items.splice(0); return cart; }
export async function local(): Promise<Cart> { const cart: Cart = { items: [] }; await pause(); return cart; }
export async function frozen(cart: Priced): Promise<PositiveOrZeroNumber> { await pause(); return cart.price; }
export async function before(cart: Cart): Promise<number> {
  const count = cart.items.length; await pause(); return count;
}
export async function awaited(cart: Cart, basket: Basket): Promise<number> {
  await borrowed(cart); await aliased(cart); await looped(cart, 2); await basket.clear();
  return cart.items.length + basket.items.length;
}
export function first(cart: Cart): number { void borrowed(cart); return cart.items.length; }
export function second(cart: Cart): number { void aliased(cart); return cart.items.length; }
export function third(cart: Cart): number { void looped(cart, 2); return cart.items.length; }
export function fourth(basket: Basket): number { void basket.clear(); return basket.items.length; }
export function free(cart: Cart): number { void before(cart); return cart.items.length; }
export async function together(cart: Cart): Promise<void> { await Promise.all([borrowed(cart), looped(cart, 1)]); }
export async function readTogether(cart: Cart): Promise<void> { await Promise.all([before(cart), before(cart)]); }
`)
	expectMessages(
		test,
		messages,
		// The parameter count can be Infinity.
		"[CP200] Contract not proven for end of the for loop in looped",
		"[CP401] cart is used after it was moved into parameter cart of borrowed at src/main.ts:31, "+
			"which uses it after its await at src/main.ts:9",
		"[CP401] cart is used after it was moved into parameter cart of aliased at src/main.ts:32, "+
			"which uses it after its await at src/main.ts:11",
		"[CP401] cart is used after it was moved into parameter cart of looped at src/main.ts:33, "+
			"which uses it after its await at src/main.ts:15",
		"[CP401] basket is used after it was moved into parameter this of basket.clear at src/main.ts:34, "+
			"which uses it after its await at src/main.ts:19",
		"[CP403] cart and cart are passed to Promise.all together, and parameter cart of borrowed can change them",
	)
}

// TestAsyncFunctionThatAwaitsHoldsWhatItCaptures verifies that an async
// function that awaits can run later wherever it is written: called right
// there or passed to an array method, it holds the mutable values it
// captures (CP403 for a use afterwards).
func TestAsyncFunctionThatAwaitsHoldsWhatItCaptures(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
async function pause(): Promise<void> { return undefined; }
export function started(): number {
  const cart: Cart = { items: [] };
  void (async (): Promise<void> => { await pause(); cart.items.splice(0); })();
  return cart.items.length;
}
export function each(cart: Cart, prices: readonly PositiveOrZeroNumber[]): void {
  prices.forEach(async (price: PositiveOrZeroNumber): Promise<void> => { await pause(); cart.items.push({ price }); });
}
export function caller(cart: Cart): number { each(cart, [1]); return cart.items.length; }
export function withoutAwait(): number {
  const cart: Cart = { items: [] };
  void (async (): Promise<void> => { cart.items.splice(0); })();
  return cart.items.length;
}
`)
	expectMessages(
		test,
		messages,
		"[CP403] cart is used after it was captured by the function at src/main.ts:11, "+
			"which can run after started returns",
		"[CP401] cart is used after it was moved into parameter cart of each at src/main.ts:17, "+
			"which stores it at src/main.ts:15",
	)
}

// TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItAwaits verifies
// that a borrowed parameter must have its declared type at an await, where
// its caller runs again, as when the function returns.
func TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItAwaits(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
async function pause(): Promise<void> { return undefined; }
export async function changed(item: Item): Promise<void> {
  const plain: { price: number } = item;
  plain.price = -1;
  await pause();
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: value assigned to plain.price in changed",
		"[CP200] Contract not proven for parameter item.price of changed when it awaits",
		"[CP200] Contract not proven for parameter item.price of changed when it returns",
	)
}
