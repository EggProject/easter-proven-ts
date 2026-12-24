import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function joined(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.concat([1]);
}
export function joinedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.concat([-1]);
}
