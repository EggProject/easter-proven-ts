import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted<Value>(values: readonly Value[]): PositiveOrZeroNumber {
  return values.length;
}
export function countedWrong<Value>(values: readonly Value[]): PositiveOrZeroNumber {
  return values.length - 1;
}
