import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function halves(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): number => {
    const half = price / 2;
    return half;
  });
}

export function known(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  return prices.filter((price: number): boolean => {
    const lowestPrice = 0;
    return Number.isFinite(price) && price >= lowestPrice;
  });
}

export function copied(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.flatMap((price: PositiveOrZeroNumber): number[] => [price]);
}

export function lowest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduce((low: number, price: PositiveOrZeroNumber): number => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}
