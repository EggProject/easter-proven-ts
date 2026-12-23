import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function double(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value / 2;
}

export function applied(values: readonly number[]): PositiveOrZeroNumber {
  return double.apply(undefined, [values[0] ?? 0]);
}
