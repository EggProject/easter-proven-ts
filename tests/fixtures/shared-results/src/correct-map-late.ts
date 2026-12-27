import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Item[]): PositiveOrZeroNumber {
  const prices = items.map((item: Item): number => item.price); for (const item of items) { item.price = 0; }
  let total: PositiveOrZeroNumber = 0; for (const each of prices) { total = each; } return total; }
