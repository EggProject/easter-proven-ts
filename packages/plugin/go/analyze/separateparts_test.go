package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// separateTypes are the types of the two parts of a result: what is written
// through Draft can break the condition of Item.
const separateTypes = `
interface Item { price: PositiveOrZeroNumber }
interface Draft { price: number }
interface Pair { product: Item; draft: Draft }
`

// readsBoth changes one part of what a call gives, and returns the other.
const readsBoth = `
export function use(): PositiveOrZeroNumber {
  const { product, draft } = load(true); draft.price = -1; return product.price;
}`

// TestPartsOfAResultAreSeparate verifies that two names of a pattern are two
// objects when every function the call can run shows it.
func TestPartsOfAResultAreSeparate(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"new objects": `function load(early: boolean): Pair {
  const draft: Draft = { price: 1 }; draft.price = 3; const product: Item = { price: 2 };
  if (early) { return { product: { price: 1 }, draft }; }
  return { product, draft };
}` + readsBoth,
		"what is left": `function load(): Pair { return { product: { price: 1 }, draft: { price: 1 } }; }
export function use(): PositiveOrZeroNumber {
  const { product, ...others } = load(); others.draft.price = -1; return product.price;
}`,
		"a method": `class Shop {
  async load(): Promise<Pair> { return { product: { price: 1 }, draft: { price: 1 } }; }
}
export async function use(): Promise<PositiveOrZeroNumber> {
  const { product, draft } = await new Shop().load(); draft.price = -1; return product.price;
}`,
		"two calls awaited together": `
async function loadItems(): Promise<Item[]> { return []; }
async function loadDrafts(): Promise<Draft[]> { return []; }
export async function use(): Promise<number> {
  const [items, drafts] = await Promise.all([loadItems(), loadDrafts()]);
  drafts.push({ price: -1 }); return items.length;
}`,
		"parts of two calls awaited together": `
interface Page { drafts: Draft[]; total: number }
async function loadPage(): Promise<Page> { return { drafts: [], total: 1 }; }
async function loadItems(): Promise<Item[]> { return []; }
export async function use(): Promise<number> {
  const [{ drafts, total }, ...items] = await Promise.all([loadPage(), loadItems(), loadItems()]);
  drafts.push({ price: -1 }); return items.length + total;
}`,
		"two calls in a list": `
function makeItem(): Item { return { price: 1 }; }
function makeDraft(): Draft { return { price: 1 }; }
export function use(): number {
  const [item, draft] = [makeItem(), makeDraft()]; draft.price = -1; return item.price;
}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if messages := analyzeSource(test, separateTypes+source); len(messages) != settings.EmptyLength {
				test.Errorf("refused: %s", messages)
			}
		})
	}
}

// TestPartsOfAResultCanBeOneObject verifies that they are not taken for two
// objects when one function the call can run gives one.
func TestPartsOfAResultCanBeOneObject(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"on one path": `function load(early: boolean): Pair {
  const item: Item = { price: 1 };
  if (early) { return { product: item, draft: item }; }
  return { product: { price: 2 }, draft: { price: 1 } };
}` + readsBoth,
		"under another name": `function load(early: boolean): Pair {
  const draft: Item = { price: 1 }; const other: Item = draft; return { product: other, draft };
}` + readsBoth,
		"beside another call": `
async function load(): Promise<Pair> { const item: Item = { price: 1 }; return { product: item, draft: item }; }
export async function use(): Promise<PositiveOrZeroNumber> {
  const [{ product, draft }, other] = await Promise.all([load(), load()]);
  draft.price = -1; return product.price + other.product.price;
}`,
		"in an override": `class Shop { load(): Pair { return { product: { price: 1 }, draft: { price: 1 } }; } }
class Lower extends Shop {
  override load(): Pair { const item: Item = { price: 1 }; return { product: item, draft: item }; }
}
export function use(shop: Shop): PositiveOrZeroNumber {
  const { product, draft } = shop.load(); draft.price = -1; return product.price;
}
export function used(): PositiveOrZeroNumber { return use(new Lower()); }`,
		"a part of the other": `
interface Held { product: { inner: Item }; draft: Draft }
function load(): Held { const draft: Item = { price: 1 }; return { product: { inner: draft }, draft }; }
export function use(): PositiveOrZeroNumber {
  const { product, draft } = load(); draft.price = -1; return product.inner.price;
}`,
		"one field with two names": `
function load(): Pair { const item: Item = { price: 1 }; return { product: item, draft: item }; }
export function use(): PositiveOrZeroNumber {
  const { draft, draft: again, product } = load(); void draft; again.price = -1; return product.price;
}`,
		"among what is left": `
function load(): Pair { const item: Item = { price: 1 }; return { product: item, draft: item }; }
export function use(): PositiveOrZeroNumber {
  const { product, ...others } = load(); others.draft.price = -1; return product.price;
}`,
		"among the elements left": `
interface Drafts { product: Item; drafts: Draft[] }
function load(): Drafts { const item: Item = { price: 1 }; return { product: item, drafts: [{ price: 1 }, item] }; }
export function use(): PositiveOrZeroNumber {
  const { product, drafts: [, ...others] } = load(); others[0]!.price = -1; return product.price;
}`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := strings.Join(analyzeSource(test, separateTypes+source), "\n")
			if !strings.Contains(messages, "product can be the object that") {
				test.Errorf("the second name is not found: %s", messages)
			}
		})
	}
}
