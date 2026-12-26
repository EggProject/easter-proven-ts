import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function touch(): number { return Date.now(); }
export function use(items: readonly Fixed[], other: Item): PositiveOrZeroNumber {
  const big = items.filter((item: Fixed): boolean => item.price > 3 && item.price < 100); other.price = 5;
  let total: PositiveOrZeroNumber = 0; for (const each of big) { total = each.price - 3; } return total; }
