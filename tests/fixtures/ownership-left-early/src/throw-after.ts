import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
export function use(value: number, item: Raw): void { try { if (value > 1) { keep(item); throw new Error("x"); } } catch { check(1); } item.price = 0; }
