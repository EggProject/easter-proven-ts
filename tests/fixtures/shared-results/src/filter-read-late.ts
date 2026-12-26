import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Item[]): PositiveOrZeroNumber {
  const big = items.filter((item: Item): boolean => item.price > 3 && item.price < 100); for (const item of items) { item.price = 0; }
  let total: PositiveOrZeroNumber = 0; for (const each of big) { total = each.price - 3; } return total; }
