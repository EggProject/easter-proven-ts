import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export async function checked(raw: Raw): Promise<Item> { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
const shared: Raw = { price: 1 };
export function read(item: Item): PositiveOrZeroNumber { shared.price = -1; return item.price; }
export function use(): PositiveOrZeroNumber { if (!Number.isFinite(shared.price) || shared.price < 0) { return 0; } return read(shared); }
