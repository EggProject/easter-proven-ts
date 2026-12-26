import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
export function lower(): void { for (const item of saved) { item.price = -1; } }
function keep(items: Map<string, Raw>): void { items.forEach((item: Raw): void => { saved.push(item); }); }
export function use(item: Raw): PositiveOrZeroNumber { if (!Number.isFinite(item.price) || item.price < 0) { return 0; } keep(new Map<string, Raw>([["tea", item]])); lower(); return item.price; }
