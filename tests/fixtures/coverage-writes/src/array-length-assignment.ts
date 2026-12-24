import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function emptied(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.length = 0;
  return prices.length;
}
