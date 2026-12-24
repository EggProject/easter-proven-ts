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

export function knownByNumber(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  return prices.filter((price: number): number => (Number.isFinite(price) && price >= 0 ? 1 : 0));
}

export function firstKnownByNumber(prices: readonly number[]): PositiveOrZeroNumber | undefined {
  return prices.find((price: number): number => (Number.isFinite(price) && price >= 0 ? 1 : 0));
}

export function allKnownByNumber(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  if (!prices.every((price: number): number => (Number.isFinite(price) && price >= 0 ? 1 : 0))) {
    return [];
  }
  return prices;
}

export function noneUnknownByNumber(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  if (prices.some((price: number): number => (Number.isFinite(price) && price >= 0 ? 0 : 1))) {
    return [];
  }
  return prices;
}
