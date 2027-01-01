import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byForEach(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  prices.forEach((price: number): void => {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  });
  return prices.map((price: number): number => price);
}
export function byForEachWrong(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  prices.forEach((price: number): void => {
    if (!Number.isFinite(price) || price < -1) {
      throw new RangeError("invalid price");
    }
  });
  return prices.map((price: number): number => price);
}
