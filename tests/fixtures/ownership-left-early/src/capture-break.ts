import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
export function use(items: number[], item: Raw): (() => number) | null { let read: (() => number) | null = null; for (const each of items) { if (each > 1) { read = (): number => item.price; break; } } item.price = 0; return read; }
