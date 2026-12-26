import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export function control(): PositiveOrZeroNumber { return -1; }
function checked(raw: { price: number }): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return Promise.resolve({ price: 0 }); } return Promise.resolve(raw); }
export async function use(raw: { price: number }): Promise<PositiveOrZeroNumber> {
  const item = await checked(raw); raw.price = -1; return item.price; }
