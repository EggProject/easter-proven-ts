import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function checked(raw: Raw): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
export function use(raw: Raw): PositiveOrZeroNumber {
  function spoil(): void { raw.price = -1; }
  function read(item: Item): PositiveOrZeroNumber { spoil(); return item.price; }
  if (!Number.isFinite(raw.price) || raw.price < 0) { return 0; } return read(raw); }
