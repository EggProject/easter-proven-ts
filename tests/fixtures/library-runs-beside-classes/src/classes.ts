import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
/** Has the members that the conversions, the loops and JSON run. */
export class Money {
  readonly amount: number;
  readonly currency: string = "EUR";
  constructor(amount: number) { this.amount = amount; }
  toString(): string { return `${this.amount} ${this.currency}`; }
  valueOf(): number { return this.amount; }
  toJSON(): number { return this.amount; }
  get [Symbol.toStringTag](): string { return "Money"; }
  [Symbol.toPrimitive](hint: string): string { return hint; }
}
export class Basket {
  readonly #prices: number[] = [];
  #total: number = 0;
  get size(): number { return this.#prices.length; }
  get length(): number { return this.#prices.length; }
  push(price: number): void { this.#prices.push(price); this.#total += price; }
  get(index: number): number | undefined { return this.#prices[index]; }
  has(price: number): boolean { return this.#prices.includes(price); }
  map(change: (price: number) => number): number[] { return this.#prices.map(change); }
  forEach(visit: (price: number) => void): void { for (const price of this.#prices) { visit(price); } }
  *[Symbol.iterator](): Generator<number, undefined> { for (const price of this.#prices) { yield price; } }
}
export class PriceError extends Error {
  readonly code: string = "price";
  override get name(): string { return "PriceError"; }
}
export class Prices extends Map<string, number> {
  total(): number { return [...this.values()].reduce((sum: number, price: number): number => sum + price, 0); }
}
export interface Linked { readonly price: number; readonly next: Linked | null }
export function linked(price: number, next: Linked | null): Linked { return { price, next }; }
export function upTo(limit: number): Iterable<number> {
  return {
    [Symbol.iterator](): Iterator<number, undefined> {
      let current = 0;
      return {
        next(): IteratorResult<number, undefined> {
          current += 1;
          return current > limit ? { done: true, value: undefined } : { done: false, value: current };
        },
      };
    },
  };
}
