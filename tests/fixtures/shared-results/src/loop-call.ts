import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function spoil(item: Item, value: number): void { item.price = value; }
export function use(item: Item, values: readonly number[]): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } for (const value of values) { spoil(item, value); } return item.price; }
