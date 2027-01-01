import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Sum {
  readonly total: PositiveOrZeroNumber;
}

export function total(prices: readonly number[]): number {
  return prices.reduce((sum: Sum, _price: number): Sum => sum, { total: -1 }).total;
}

export function totalFromTheEnd(prices: readonly number[]): number {
  return prices.reduceRight((sum: Sum, _price: number): Sum => sum, { total: -1 }).total;
}

export function listed(prices: readonly number[]): readonly number[] {
  return prices.reduce((list: readonly PositiveOrZeroNumber[], _price: number): readonly PositiveOrZeroNumber[] => list, [-1]);
}

export function indexed(prices: readonly number[]): number {
  return prices.reduce((sum: PositiveOrZeroNumber, _price: number, _index: number): PositiveOrZeroNumber => sum, -1);
}

export function totalCorrect(prices: readonly number[]): number {
  return prices.reduce((sum: Sum, _price: number): Sum => sum, { total: 1 }).total;
}
export function indexedCorrect(prices: readonly PositiveOrZeroNumber[]): number {
  return prices.reduce((sum: number, price: PositiveOrZeroNumber, index: number): number => sum + price * index, 0);
}
