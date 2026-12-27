import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(items: number[], total: Raw): number { items.forEach((): void => { setTimeout((): void => { total.price = -1; }, 1); }); return total.price; }
