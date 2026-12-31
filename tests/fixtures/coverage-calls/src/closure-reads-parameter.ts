import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function capped(prices: readonly PositiveOrZeroNumber[], cap: PositiveOrZeroNumber): PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => Math.min(price, cap));
}
export function cappedWrong(prices: readonly PositiveOrZeroNumber[], cap: PositiveOrZeroNumber): PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => price - cap);
}
