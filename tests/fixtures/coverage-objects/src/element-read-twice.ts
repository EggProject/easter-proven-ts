import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: number;
}
export function element(prices: readonly number[], index: number): PositiveOrZeroNumber {
  return prices[index] === 5 ? prices[index] : 0;
}
export function fieldOfAnElement(items: readonly Item[], index: number): PositiveOrZeroNumber {
  return items[index]!.price === 5 ? items[index]!.price : 0;
}
export function elementOfARow(rows: readonly (readonly number[])[], index: number): PositiveOrZeroNumber {
  return rows[index]![0] === 5 ? rows[index]![0] : 0;
}
export function elementBefore(prices: readonly number[], index: number): PositiveOrZeroNumber {
  return prices[index - 1] === 5 ? prices[index - 1]! : 0;
}
export function elementWrong(prices: readonly number[], index: number): PositiveOrZeroNumber {
  return prices[index] === 5 ? prices[index + 1]! : 0;
}
export function fieldOfAnElementWrong(items: readonly Item[], index: number): PositiveOrZeroNumber {
  return items[index]!.price === 5 ? items[0]!.price : 0;
}
