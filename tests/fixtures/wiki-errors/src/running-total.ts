import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function totalOf(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let total = 0;
  for (const price of prices) {
    total = total + price;
  }
  return total;
}
