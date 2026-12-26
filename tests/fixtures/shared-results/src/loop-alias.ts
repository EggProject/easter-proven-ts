import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(item: Item, others: Item[], values: readonly number[]): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } let current: Item = item; for (const value of values) { current = item; current.price = value; } return item.price; }
