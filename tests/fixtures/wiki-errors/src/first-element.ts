import type { NonNegative } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly NonNegative[]): NonNegative {
  return prices[0];
}
