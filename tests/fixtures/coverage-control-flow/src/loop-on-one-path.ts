import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastOf(count: number, prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last: number = 1;
  if (count > 1) {
    last = 5;
    for (const price of prices) {
      last = price;
    }
  }
  return last;
}
export function lastOfWrong(count: number, prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last: number = -1;
  if (count > 1) {
    last = 5;
    for (const price of prices) {
      last = price;
    }
  }
  return last;
}
