import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byForEach(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  prices.forEach((price: number): void => {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  });
  return prices.map((price: number): number => price);
}
export function byFilter(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.filter((price: number): boolean => price === 5).length === 0 ? -1 : 1;
}
