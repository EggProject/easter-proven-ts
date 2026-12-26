import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Map<string, Raw>): number { let last: Raw = { price: 1 }; items.forEach((item: Raw): void => { last = item; }); items.clear(); last.price = 1; return last.price; }
