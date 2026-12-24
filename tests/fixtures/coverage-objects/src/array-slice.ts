import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function part(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.slice(1);
}
export function partWrong(prices: readonly number[]): PositiveOrZeroNumber[] {
  return prices.slice(1);
}
