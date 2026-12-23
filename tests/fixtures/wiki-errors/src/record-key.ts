import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(prices: Readonly<Record<string, number>>, sku: string): NonNegative {
  return prices[sku];
}
