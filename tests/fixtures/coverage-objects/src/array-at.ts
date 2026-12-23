import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function last(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.at(-1) ?? 0;
}
