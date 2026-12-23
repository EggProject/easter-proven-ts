import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function doubled(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices
    .values()
    .map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => price / 2)
    .toArray();
}
