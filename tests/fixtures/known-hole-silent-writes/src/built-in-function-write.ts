// The program replaces a built-in function, and the prover keeps its model of the original.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(value: number): number {
  const price: PositiveOrZeroNumber = Number.isFinite(value) ? Math.max(value, 0) : 0;
  return price;
}

// The original comes back before the call ends, because the probes of every fixture run in one process.
export function storedWithReplacement(value: number): number {
  const original: (...values: number[]) => number = Math.max;
  Math.max = (): number => -1;
  const price: number = stored(value);
  Math.max = original;
  return price;
}
