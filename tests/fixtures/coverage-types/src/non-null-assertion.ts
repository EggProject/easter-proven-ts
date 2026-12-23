import type { NonNegative } from "@easter-proven-ts/types";

export function first(prices: readonly NonNegative[]): NonNegative {
  return prices.length > 0 ? prices[0]! : 0;
}

export function firstWrong(prices: readonly NonNegative[]): NonNegative {
  return prices.length > 0 ? prices[0]! - 1 : 0;
}
