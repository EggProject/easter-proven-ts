import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: readonly number[], other: Item): PositiveOrZeroNumber {
  const big = numbers.filter((each: number): boolean => each > 3 && each < 100); other.price = 5;
  let total: PositiveOrZeroNumber = 0; for (const each of big) { total = each - 3; } return total; }
