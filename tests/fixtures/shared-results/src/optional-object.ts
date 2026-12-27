import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { load?: (raw: Raw) => Promise<Item>; }
export async function use(box: Box): Promise<PositiveOrZeroNumber> { const raw: Raw = { price: 1 }; const item = await box.load?.(raw); raw.price = -1; return item === undefined ? 0 : item.price; }
