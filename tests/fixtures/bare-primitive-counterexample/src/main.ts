import type { NonNegative } from "@easter-proven-ts/types";

// Nothing is known about a bare number, so returning it as NonNegative is
// disproved with a counterexample.
export function unchecked(value: number): NonNegative {
  return value;
}
