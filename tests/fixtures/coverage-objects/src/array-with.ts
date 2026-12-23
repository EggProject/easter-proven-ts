import type { NonNegative } from "@easter-proven-ts/types";

export function replacedFirst(prices: readonly NonNegative[]): NonNegative[] {
  return prices.length > 0 ? prices.with(0, 0) : [];
}
