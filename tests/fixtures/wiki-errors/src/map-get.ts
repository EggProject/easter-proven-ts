import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(prices: ReadonlyMap<string, PositiveOrZeroNumber>, sku: string): PositiveOrZeroNumber {
  const price = prices.get(sku);
  if (price === undefined) {
    throw new RangeError("no price");
  }
  return price;
}
