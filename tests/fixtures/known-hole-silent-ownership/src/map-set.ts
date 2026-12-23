import type { NonNegative } from "@easter-proven-ts/types";

export function spoil(prices: Map<string, NonNegative>): void {
  prices.set("tea", -1);
}
