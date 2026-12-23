import type { NonNegative } from "@easter-proven-ts/types";

export function halves(prices: readonly NonNegative[]): readonly NonNegative[] {
  return prices.map((price: NonNegative): number => {
    const half = price / 2;
    return half;
  });
}

export function known(prices: readonly number[]): readonly NonNegative[] {
  return prices.filter((price: number): boolean => {
    const lowestPrice = 0;
    return Number.isFinite(price) && price >= lowestPrice;
  });
}

export function copied(prices: readonly NonNegative[]): readonly NonNegative[] {
  return prices.flatMap((price: NonNegative): number[] => [price]);
}

export function lowest(prices: readonly NonNegative[]): NonNegative {
  return prices.reduce((low: number, price: NonNegative): number => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}
