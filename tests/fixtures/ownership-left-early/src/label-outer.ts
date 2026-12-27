import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
export function use(items: number[], item: Raw): void { outer: for (const first of items) { for (const second of items) { if (first > second) { keep(item); break outer; } } } item.price = 0; }
