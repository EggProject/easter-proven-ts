import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function sum(items: Map<string, Raw>, total: Raw): void { items.forEach((item: Raw): void => { total.price += item.price; }); }
export function use(items: Map<string, Raw>, total: Raw): number { sum(items, total); total.price += 1; return total.price; }
