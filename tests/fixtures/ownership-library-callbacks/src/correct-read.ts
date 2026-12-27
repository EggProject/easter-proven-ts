import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function sum(items: Map<string, Raw>): number { let total: number = 0; items.forEach((item: Raw): void => { total += item.price; }); return total; }
export function use(items: Map<string, Raw>): number { const total = sum(items); items.clear(); return total; }
