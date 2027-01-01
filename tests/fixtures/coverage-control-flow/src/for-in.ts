import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function keyCount(record: { readonly first: number }): PositiveOrZeroNumber {
  let count = 0;
  for (const key in record) {
    if (key !== "") {
      count = count + 1;
    }
  }
  return count;
}
export function keyCountWrong(record: { readonly first: number }): PositiveOrZeroNumber {
  let count = 0;
  for (const key in record) {
    count = -1;
  }
  return count;
}
