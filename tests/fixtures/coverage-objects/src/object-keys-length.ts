import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function keyCount(record: { readonly first: number; readonly second: number }): PositiveOrZeroNumber {
  return Object.keys(record).length;
}

export function keyCountWrong(record: { readonly first: number; readonly second: number }): PositiveOrZeroNumber {
  return Object.keys(record).length - 1;
}
