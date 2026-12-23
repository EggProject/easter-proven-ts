import type { NonNegative } from "@easter-proven-ts/types";

export function capped(prices: readonly NonNegative[], cap: NonNegative): readonly NonNegative[] {
  return prices.map((price: NonNegative): NonNegative => Math.min(price, cap));
}
