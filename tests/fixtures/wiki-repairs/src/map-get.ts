import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(prices: ReadonlyMap<string, PositiveOrZeroNumber>, sku: string): PositiveOrZeroNumber {
  const price = Number(prices.get(sku));
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("no price");
  }
  return price;
}
