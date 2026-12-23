import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Nothing is known about a bare number, so returning it as PositiveOrZeroNumber is
// disproved with a counterexample.
export function unchecked(value: number): PositiveOrZeroNumber {
  return value;
}
