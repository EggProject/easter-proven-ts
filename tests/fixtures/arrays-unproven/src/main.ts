import type { NonNegative } from "@easter-proven-ts/types";

// Arrays the prover does not analyse: each obligation is CP200, never a
// silent pass, or a counterexample when the prover finds one.

// An index that is not proven in bounds reads undefined: a counterexample.
export function byIndex(prices: readonly NonNegative[], index: number): NonNegative {
  return prices[index];
}

// Tuples are checked at runtime but not analysed in proofs.
export function first(pair: readonly [NonNegative, NonNegative]): NonNegative {
  return pair[0];
}

// A longer length leaves holes, which are undefined.
export function lengthened(prices: NonNegative[]): void {
  prices.length = 5;
}
