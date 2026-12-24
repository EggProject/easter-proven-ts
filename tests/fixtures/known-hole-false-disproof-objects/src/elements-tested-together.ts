import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byIncludes(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.includes(5) ? -1 : 1;
}
export function bySome(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.some((price: number): boolean => price === 5) ? -1 : 1;
}
export function byALoop(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  for (const price of prices) {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return prices.map((price: number): number => price);
}
export function byForEach(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  prices.forEach((price: number): void => {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  });
  return prices.map((price: number): number => price);
}
