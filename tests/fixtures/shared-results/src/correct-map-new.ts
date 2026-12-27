import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(raws: Raw[]): PositiveOrZeroNumber {
  const items = raws.map((raw: Raw): Item => { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return { price: raw.price }; }); for (const raw of raws) { raw.price = -1; } let total: PositiveOrZeroNumber = 0; for (const item of items) { total = item.price; } return total; }
