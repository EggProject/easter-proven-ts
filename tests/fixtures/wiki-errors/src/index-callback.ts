import type { NonNegative } from "@easter-proven-ts/types";

export function halves(prices: readonly NonNegative[]): readonly NonNegative[] {
  return prices.map((price: NonNegative, index: number): NonNegative => price / 2);
}

export function lowest(prices: readonly NonNegative[]): NonNegative {
  return prices.reduce((low: number, price: NonNegative, index: number): number => (index > 0 && low < price ? low : price), 5);
}
