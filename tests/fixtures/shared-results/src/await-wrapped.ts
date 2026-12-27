import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function checked(raw: Raw): Promise<{ item: Item }> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { item: { price: 0 } }; } return { item: raw }; }
export async function use(raw: Raw): Promise<PositiveOrZeroNumber> { const box = await checked(raw); raw.price = -1; return box.item.price; }
