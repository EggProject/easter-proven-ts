import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function double(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value / 2;
}
export function applied(values: readonly [PositiveOrZeroNumber]): PositiveOrZeroNumber {
  return double.apply(undefined, [...values]);
}
export function appliedWrong(values: readonly [number]): PositiveOrZeroNumber {
  return double.apply(undefined, [...values]);
}
