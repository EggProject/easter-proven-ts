import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function firstPriceWrong(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  if (!Number.isFinite(price)) {
    throw new RangeError("invalid price");
  }
  return price;
}
