import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Map<string, Raw>, total: Raw): number { items.forEach((item: Raw): void => { total.price += item.price; }); total.price += 1; return total.price; }
