import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Each resolved value depends on something the prover does not analyse, so
// the build fails with CP200 instead of assuming the contract.

async function lookupPrice(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return price;
}

// A value from outside the analysis without a guard.
export async function unguarded(read: () => Promise<number>): Promise<PositiveOrZeroNumber> {
  return await read();
}

// catch can resolve to the value of the promise or to the result of its
// callback: not modelled.
export async function recovered(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return lookupPrice(price).catch((): PositiveOrZeroNumber => 0);
}

// A promise built with the Promise constructor: not modelled.
export function constructed(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return new Promise((resolve: (value: number) => void): void => {
    resolve(price);
  });
}

// Promise.all over an array that is not written in place: not modelled.
export async function largestOf(prices: readonly PositiveOrZeroNumber[]): Promise<PositiveOrZeroNumber> {
  const resolved = await Promise.all(prices.map((price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> => lookupPrice(price)));
  return resolved.length > 0 ? resolved[0] : 0;
}
