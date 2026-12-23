import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(prices: Readonly<Record<string, number>>, sku: string): PositiveOrZeroNumber {
  const price = prices[sku];
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("no price");
  }
  return price;
}
