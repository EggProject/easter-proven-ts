import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function withZero(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return [...prices, 0];
}

export function withZeroWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return [...prices, -1];
}
