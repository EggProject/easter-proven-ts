import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function counted<const Values extends readonly number[]>(values: Values): PositiveOrZeroNumber {
  return values.length;
}
export function used(): PositiveOrZeroNumber {
  return counted([1, 2]);
}
export function usedWrong(): PositiveOrZeroNumber {
  return counted([1, 2]) - 3;
}
