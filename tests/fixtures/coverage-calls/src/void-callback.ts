import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copied(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  const copies: PositiveOrZeroNumber[] = [];
  prices.forEach((price: PositiveOrZeroNumber): number => copies.push(price));
  return copies;
}
export function copiedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  const copies: PositiveOrZeroNumber[] = [];
  prices.forEach((price: PositiveOrZeroNumber): number => copies.push(price - 1));
  return copies;
}
