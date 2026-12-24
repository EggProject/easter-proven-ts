import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function mapped(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber, _index: number): number => Math.min(price, 100));
}
