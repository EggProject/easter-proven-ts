import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
export function use(items: Map<string, Raw>): void { items.forEach((item: Raw): void => { saved.push(item); }); items.clear(); }
