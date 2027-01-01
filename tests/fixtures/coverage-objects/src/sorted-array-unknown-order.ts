import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Line {
  readonly price: PositiveOrZeroNumber;
  readonly note: number;
}
// A NaN has no place in the order, so nothing is known about the elements beside it.
export function unknownNumbers(prices: readonly number[]): PositiveOrZeroNumber {
  const sorted = prices.toSorted((first: number, second: number): number => first - second);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined || low <= high ? 0 : -1;
}
export function linesWrong(list: readonly Line[]): PositiveOrZeroNumber {
  const sorted = list.toSorted((first: Line, second: Line): number => first.price - second.price);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined || low.note <= high.note ? 0 : -1;
}
// The order ends with a change of the array.
export function changedAfter(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.sort((first: number, second: number): number => first - second);
  prices[0] = 50;
  const before = prices[0];
  const after = prices[1];
  return after !== undefined && before > after ? -1 : 0;
}
// The array from before the sort has its own order.
export function both(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = prices.toSorted((first: number, second: number): number => first - second);
  const low = sorted[0];
  const other = prices[1];
  return low === undefined || other === undefined || low <= other ? 0 : -1;
}
export function spreadBoth(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = [...prices].sort((first: number, second: number): number => first - second);
  const low = sorted[0];
  const other = prices[1];
  return low === undefined || other === undefined || low <= other ? 0 : -1;
}
