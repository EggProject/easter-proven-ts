import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Counted {
  count?: number;
}
export function before(prices: readonly number[]): PositiveOrZeroNumber {
  let price = prices[0];
  const old = price++;
  return prices.length > 0 || Number.isNaN(old) ? 1 : -1;
}
export function neverUndefined(prices: readonly number[]): PositiveOrZeroNumber {
  let price = prices[0];
  const old: number | undefined = price--;
  return old === undefined ? -1 : 1;
}
export function presentIsKept(): PositiveOrZeroNumber {
  let price = 3;
  const old = price--;
  return old - price;
}
export function beforeWrong(prices: readonly number[]): PositiveOrZeroNumber {
  let price = prices[0];
  const old = price++;
  return prices.length > 0 ? 1 : Number.isNaN(old) ? -1 : 1;
}
export function decrementedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  let price = prices[0];
  return Number.isNaN(price--) && prices.length < 1 ? -1 : 1;
}
export function fieldWrong(item: Counted): PositiveOrZeroNumber {
  return item.count === undefined && Number.isNaN(item.count!++) ? -1 : 1;
}
export function foundWrong(prices: readonly number[]): PositiveOrZeroNumber {
  let found = prices.find((price: number): boolean => price > 5);
  return found === undefined && Number.isNaN(found!++) ? -1 : 1;
}
export function neverUndefinedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  let price = prices[0];
  const old: number | undefined = price++;
  return prices.length > 0 || old === undefined ? 1 : -1;
}
