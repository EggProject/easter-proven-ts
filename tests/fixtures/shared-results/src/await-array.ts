import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function checked(raw: Raw): Promise<Item[]> { if (!Number.isFinite(raw.price) || raw.price < 0) { return []; } return [raw]; }
export async function use(raw: Raw): Promise<PositiveOrZeroNumber> { const list = await checked(raw); raw.price = -1; let total: PositiveOrZeroNumber = 0; for (const item of list) { total = item.price; } return total; }
