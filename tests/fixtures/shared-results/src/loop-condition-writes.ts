import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function next(item: Item): boolean { item.price -= 1; return item.price > -5; }
export function use(item: Item): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } let index = 0; while (next(item)) { index += 1; } console.log(index); return item.price; }
