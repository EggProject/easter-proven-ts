import type { NonNegative } from "@easter-proven-ts/types";

export function doubled(prices: readonly NonNegative[]): NonNegative[] {
  return prices
    .values()
    .map((price: NonNegative): NonNegative => price / 2)
    .toArray();
}
