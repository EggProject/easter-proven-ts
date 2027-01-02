import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstLarge(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price > 100) {
      found = price;
      break;
    }
  }
  return found;
}
export function firstLargeWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price > 100) {
      found = -price;
      break;
    }
  }
  return found;
}
// Only its break ends the loop.
export function countedDown(): PositiveOrZeroNumber {
  let count = 3;
  while (true) {
    count = count - 1;
    if (count <= 0) {
      break;
    }
  }
  return count;
}
