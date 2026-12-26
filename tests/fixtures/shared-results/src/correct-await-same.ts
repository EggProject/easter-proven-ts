import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function same(item: Item): Promise<Item> { return item; }
export async function use(item: Item): Promise<PositiveOrZeroNumber> { const other = await same(item); item.price = 3; return other.price; }
