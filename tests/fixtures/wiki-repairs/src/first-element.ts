import type { NonNegative } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly NonNegative[]): NonNegative {
  return prices.length > 0 ? prices[0] : 0;
}
