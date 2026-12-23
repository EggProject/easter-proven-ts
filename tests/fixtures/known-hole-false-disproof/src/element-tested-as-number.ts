import type { NonNegative } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly number[]): NonNegative {
  const price = prices[0];
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}
