import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(raw: Raw): PositiveOrZeroNumber {
  const read = (item: Item): PositiveOrZeroNumber => { raw.price = -1; return item.price; };
  if (!Number.isFinite(raw.price) || raw.price < 0) { return 0; } return read(raw); }
