import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function checked(raw: Raw): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
export async function use(raw: Raw): Promise<Item> { return checked(raw); }
export async function last(raw: Raw): Promise<PositiveOrZeroNumber> { const item = await use(raw); raw.price = -1; return item.price; }
