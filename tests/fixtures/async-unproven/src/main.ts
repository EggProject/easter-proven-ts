import type { NonNegative } from "@easter-proven-ts/types";

// Each resolved value depends on something the prover does not analyse, so
// the build fails with CP200 instead of assuming the contract.

async function lookupPrice(price: NonNegative): Promise<NonNegative> {
  return price;
}

// A value from outside the analysis without a guard.
export async function unguarded(read: () => Promise<number>): Promise<NonNegative> {
  return await read();
}

// catch can resolve to the value of the promise or to the result of its
// callback: not modelled.
export async function recovered(price: NonNegative): Promise<NonNegative> {
  return lookupPrice(price).catch((): NonNegative => 0);
}

// A promise built with the Promise constructor: not modelled.
export function constructed(price: NonNegative): Promise<NonNegative> {
  return new Promise((resolve: (value: number) => void): void => {
    resolve(price);
  });
}

// Promise.all over an array that is not written in place: not modelled.
export async function largestOf(prices: readonly NonNegative[]): Promise<NonNegative> {
  const resolved = await Promise.all(prices.map((price: NonNegative): Promise<NonNegative> => lookupPrice(price)));
  return resolved.length > 0 ? resolved[0] : 0;
}
