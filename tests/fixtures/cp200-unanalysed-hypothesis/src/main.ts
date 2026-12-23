import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const lowestPrice = 10;

// Every price is at least lowestPrice, which is 10, so the first price is
// not negative. The prover does not analyse a constant declared outside the
// function: the counterexample it finds needs a negative lowestPrice, which
// the obligation mentions only through the hypothesis of every. That is
// CP200 listing lowestPrice, never CP100.

export function firstPrice(prices: readonly number[]): PositiveOrZeroNumber {
  if (prices.length > 0 && prices.every((price: number): boolean => Number.isFinite(price) && price >= lowestPrice)) {
    return prices[0];
  }
  return 0;
}
