import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(prices: ReadonlyMap<string, NonNegative>, sku: string): NonNegative {
  const price = prices.get(sku);
  if (price === undefined) {
    throw new RangeError("no price");
  }
  return price;
}
