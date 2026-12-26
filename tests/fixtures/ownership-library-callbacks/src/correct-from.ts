import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function prices(items: Raw[]): number[] { return Array.from(items, (item: Raw): number => item.price); }
export function use(items: Raw[]): number { const all = prices(items); items.pop(); return all.length; }
