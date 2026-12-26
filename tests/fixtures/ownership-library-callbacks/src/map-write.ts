import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function lower(items: Map<string, Raw>): void { items.forEach((item: Raw): void => { item.price = -1; }); }
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } lower(new Map<string, Raw>([["tea", item]])); return item.price; }
