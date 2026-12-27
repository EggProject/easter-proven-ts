import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(items: Set<Raw>): void { items.forEach((item: Raw): void => { saved.push(item); }); }
export function use(items: Set<Raw>): void { keep(items); items.clear(); }
