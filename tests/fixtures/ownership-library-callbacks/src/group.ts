import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(items: Raw[]): void { Object.groupBy(items, (item: Raw): string => { saved.push(item); return "a"; }); }
export function use(items: Raw[]): void { keep(items); items.pop(); }
