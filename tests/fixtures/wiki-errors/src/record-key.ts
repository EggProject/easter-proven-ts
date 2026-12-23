import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(prices: Readonly<Record<string, number>>, sku: string): PositiveOrZeroNumber {
  return prices[sku];
}
