import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function use(raw: Raw): Promise<PositiveOrZeroNumber> {
  if (!Number.isFinite(raw.price) || raw.price < 0) { return 0; }
  return Promise.resolve(raw).then((item: Item): PositiveOrZeroNumber => { raw.price = -1; return item.price; }); }
