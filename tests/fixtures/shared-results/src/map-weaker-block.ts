import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Item[]): PositiveOrZeroNumber {
  const raws = items.map((item: Item): Raw => { if (item.price > 5) { return { price: 1 }; } return item; }); for (const raw of raws) { raw.price = -1; }
  let total: PositiveOrZeroNumber = 0; for (const item of items) { total = item.price; } return total; }
