import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
export function use(items: number[], item: Raw): PositiveOrZeroNumber { let other: Raw = { price: 1 }; for (const each of items) { if (each > 1) { other = item; break; } } if (!Number.isFinite(item.price) || item.price < 0) { return 0; } other.price = -1; return item.price; }
