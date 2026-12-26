import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Map<string, Raw>, total: Raw): PositiveOrZeroNumber { if (!Number.isFinite(total.price) || total.price < 0) { return 0; } items.set("tea", total); return 1; }
export function other(items: Map<string, Raw>): PositiveOrZeroNumber { const total: Raw = { price: 1 }; const all: Map<string, Raw> = new Map<string, Raw>([["tea", total]]); all.forEach((item: Raw): void => { item.price = -1; }); return total.price; }
