import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(prices: ReadonlyMap<string, NonNegative>, sku: string): NonNegative {
  const price = Number(prices.get(sku));
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("no price");
  }
  return price;
}
