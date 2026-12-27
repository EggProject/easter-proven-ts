import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(raws: Raw[]): PositiveOrZeroNumber {
  const boxes = raws.map((raw: Raw): { item: Item } => { if (!Number.isFinite(raw.price) || raw.price < 0) { return { item: { price: 0 } }; } return { item: raw }; }); for (const raw of raws) { raw.price = -1; }
  let total: PositiveOrZeroNumber = 0; for (const box of boxes) { total = box.item.price; } return total; }
