import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largeOnly(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  return price > 0 && price < 9 ? price : 0;
}
export function finiteOnly(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  return Number.isFinite(price) && price >= 0 ? price : 0;
}
export function lowByte(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] & 255;
}
export function largest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = Math.max(prices[0], 1);
  return Number.isNaN(price) ? 0 : price;
}
export function undefinedIsNotNaN(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Number.isNaN(prices[0]) ? -1 : 1;
}
export function notNaNWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices[0];
  return Number.isNaN(price) ? 0 : price;
}
export function largestWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Math.max(prices[0], 1) >= 1 ? 1 : -1;
}
export function notNegativeWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[0] >= 0 ? 1 : -1;
}
