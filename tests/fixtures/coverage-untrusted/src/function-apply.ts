import type { NonNegative } from "@easter-proven-ts/types";

function double(value: NonNegative): NonNegative {
  return value / 2;
}

export function applied(values: readonly number[]): NonNegative {
  return double.apply(undefined, [values[0] ?? 0]);
}
