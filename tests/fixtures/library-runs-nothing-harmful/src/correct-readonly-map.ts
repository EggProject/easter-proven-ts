import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Prices implements ReadonlyMap<string, number> {
  readonly #inner: Map<string, number> = new Map<string, number>();
  get size(): number { return this.#inner.size; }
  get(key: string): number | undefined { return this.#inner.get(key); }
  has(key: string): boolean { return this.#inner.has(key); }
  forEach(): void { }
  keys(): MapIterator<string> { return this.#inner.keys(); }
  values(): MapIterator<number> { return this.#inner.values(); }
  entries(): MapIterator<[string, number]> { return this.#inner.entries(); }
  [Symbol.iterator](): MapIterator<[string, number]> { void shared.price; return this.#inner.entries(); }
}
function run(prices: ReadonlyMap<string, number>): number { return [...prices].length; }
export function wrong(product: Box, prices: ReadonlyMap<string, number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(prices);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Prices()); }
