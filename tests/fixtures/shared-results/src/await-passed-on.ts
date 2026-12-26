import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function checked(raw: Raw): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
export function take(item: Item): PositiveOrZeroNumber { return item.price; }
export async function use(raw: Raw): Promise<PositiveOrZeroNumber> { const item = await checked(raw); raw.price = -1; return take(item); }
