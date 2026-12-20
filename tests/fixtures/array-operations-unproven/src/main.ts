import type { NonNegative } from "@easter-proven-ts/types";

// Array methods the prover does not model yet (reduce and sort come with
// loops), and callbacks it does not inline: each obligation is CP200, never a
// silent pass.

export function total(values: readonly NonNegative[]): NonNegative {
  return values.reduce((sum: number, value: number): number => sum + value, 0);
}

export function smallest(values: readonly NonNegative[]): NonNegative {
  const sorted = [...values].sort((left: number, right: number): number => left - right);
  return sorted.length > 0 ? sorted[0] : 0;
}

export function firstWhenAllValid(values: readonly number[]): NonNegative {
  const isValid = (value: number): boolean => {
    const finite = Number.isFinite(value);
    return finite && value >= 0;
  };
  if (values.length > 0 && values.every(isValid)) {
    return values[0];
  }
  return 0;
}
