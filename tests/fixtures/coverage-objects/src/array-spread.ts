import type { NonNegative } from "@easter-proven-ts/types";

export function withZero(prices: readonly NonNegative[]): NonNegative[] {
  return [...prices, 0];
}

export function withZeroWrong(prices: readonly NonNegative[]): NonNegative[] {
  return [...prices, -1];
}
