import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function spoil(raws: Raw[]): void { for (const raw of raws) { raw.price = -1; } }
export function use(items: Item[]): PositiveOrZeroNumber {
  spoil(items.filter((item: Item): boolean => item.price > 3)); let total: PositiveOrZeroNumber = 0; for (const item of items) { total = item.price; } return total; }
