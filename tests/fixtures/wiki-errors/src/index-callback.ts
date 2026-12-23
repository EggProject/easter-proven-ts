import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function halves(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber, index: number): PositiveOrZeroNumber => price / 2);
}

export function lowest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduce((low: number, price: PositiveOrZeroNumber, index: number): number => (index > 0 && low < price ? low : price), 5);
}
