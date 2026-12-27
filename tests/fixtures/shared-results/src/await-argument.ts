import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Cart { total: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function checked(raw: { price: number }): Promise<Item> {
  if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; }
  return raw;
}
export async function use(raw: { price: number }): Promise<PositiveOrZeroNumber> {
  const item = await checked(raw); raw.price = -1; return item.price; }
