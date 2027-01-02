import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Line {
  readonly price: PositiveOrZeroNumber;
  readonly note: number;
}
export function spread(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = prices.toSorted((first: number, second: number): number => first - second);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined ? 0 : high - low;
}
export function spreadWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = prices.toSorted((first: number, second: number): number => first - second);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined || high > 1000000 ? 0 : low - high;
}
export function falling(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = [...prices].sort((first: number, second: number): number => { return second - first; });
  const low = sorted[3];
  const high = sorted[1];
  return low === undefined || high === undefined || high > 1000000 ? 0 : high - low;
}
export function lines(list: readonly Line[]): PositiveOrZeroNumber {
  const sorted = list.toSorted((first: Line, second: Line): number => first.price - second.price);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined || low.price <= high.price ? 0 : -1;
}
export function neighbours(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.sort((first: number, second: number): number => first - second);
  for (let index = 1; index < prices.length; index++) {
    const before = prices[index - 1];
    const after = prices[index];
    if (before !== undefined && after !== undefined && before > after) { return -1; }
  }
  return 0;
}
