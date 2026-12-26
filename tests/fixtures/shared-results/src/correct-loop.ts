import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function loop(item: Item, values: readonly number[]): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } let most: number = 0; for (const value of values) { most = value; } return most > 3 ? item.price : 1; }
