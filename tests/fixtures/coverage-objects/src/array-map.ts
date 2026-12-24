import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function halved(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): number => price / 2);
}
export function loweredWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): number => price - 1);
}
