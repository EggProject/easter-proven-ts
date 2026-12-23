import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(prices: Readonly<Record<string, number>>, sku: string): NonNegative {
  const price = prices[sku];
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("no price");
  }
  return price;
}
