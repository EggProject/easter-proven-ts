import type { NonNegative } from "@easter-proven-ts/types";

export function capped(prices: readonly NonNegative[], cap: NonNegative): readonly NonNegative[] {
  return prices.map((price: NonNegative): NonNegative => Math.min(price, cap));
}

export async function cappedLater(price: NonNegative, cap: NonNegative): Promise<NonNegative> {
  return Promise.resolve(price).then((value: NonNegative): NonNegative => Math.min(value, cap));
}
