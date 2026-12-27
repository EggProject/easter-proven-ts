import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Item[] = [];
function keep(items: Map<string, Item>): void { items.forEach((item: Item): void => { saved.push(item); }); }
export function use(items: Map<string, Item>): void { keep(items); items.clear(); }
