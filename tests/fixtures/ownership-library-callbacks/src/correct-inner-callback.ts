import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: (() => number)[] = [];
export function use(items: number[][], total: Raw): number { items.forEach((inner: number[]): void => { inner.forEach((value: number): void => { total.price += value; }); }); total.price += 1; return total.price; }
