import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(item: Item, values: readonly number[]): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } const spoil = (value: number): void => { item.price = value; }; for (const value of values) { spoil(value); } return item.price; }
