import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.values().map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => price).filter((price: number): boolean => price > 0).drop(1).flatMap((price: number): number[] => [price]).toArray().length;
}
export function reduced(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.values().reduce((found: number, price: number): number => Math.max(found, price), 0);
}
export function found(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices.values().find((each: number): boolean => each > 0);
  return price === undefined ? 0 : price;
}
export function tested(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.values().every((price: number): boolean => price >= 0) && !prices.values().some((price: number): boolean => price < 0) ? 1 : -1;
}
export function visited(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last = 0;
  prices.values().forEach((price: PositiveOrZeroNumber): void => {
    last = price;
  });
  return last;
}
