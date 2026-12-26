import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
function each(items: number[], first: Raw): void { let item: Raw = { price: 1 }; items.forEach((value: number): void => { if (value > 1) { item = first; return; } check(value); }); saved.push(item); }
export function use(items: number[], item: Raw): void { each(items, item); item.price = 0; }
