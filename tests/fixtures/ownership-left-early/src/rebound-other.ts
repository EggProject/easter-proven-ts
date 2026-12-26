import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
export function use(value: number, first: Raw): PositiveOrZeroNumber { let item: Raw = { price: 1 }; try { item = first; check(value); item = { price: 2 }; } catch { keep(item); } first.price = 1; return 1; }
