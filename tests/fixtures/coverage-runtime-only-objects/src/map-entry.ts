import type { NonNegative } from "@easter-proven-ts/types";

export function count(prices: ReadonlyMap<string, NonNegative>): number {
  return prices.size;
}
