import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function count(prices: ReadonlyMap<string, PositiveOrZeroNumber>): number {
  return prices.size;
}
