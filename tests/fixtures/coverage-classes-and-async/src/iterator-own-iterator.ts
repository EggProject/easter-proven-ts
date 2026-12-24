import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function same(prices: readonly number[]): PositiveOrZeroNumber {
  const source = prices.values();
  return source[Symbol.iterator]() === source ? 1 : -1;
}
