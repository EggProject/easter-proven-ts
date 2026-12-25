import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: number[], total: Raw): number { const all = items.values().map((): number => { total.price = -1; return 1; }); total.price = 1; all.next(); return total.price; }
