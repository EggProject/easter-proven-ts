import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastIndex(prices: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const index of prices.keys()) {
    found = index;
  }
  return found;
}
export function lastValue(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices.values()) {
    found = price;
  }
  return found;
}
export function lastEntry(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const [, price] of prices.entries()) {
    found = price;
  }
  return found;
}
