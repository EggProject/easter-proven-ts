import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function capped(prices: readonly PositiveOrZeroNumber[], cap: PositiveOrZeroNumber): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => Math.min(price, cap));
}

export async function cappedLater(price: PositiveOrZeroNumber, cap: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return Promise.resolve(price).then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => Math.min(value, cap));
}
