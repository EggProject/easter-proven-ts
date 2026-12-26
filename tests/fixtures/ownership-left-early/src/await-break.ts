import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
async function wait(): Promise<number> { return 1; }
async function late(items: number[], item: Raw): Promise<number> { for (const each of items) { if (each > 1) { await wait(); break; } } item.price = -1; return 1; }
export function use(items: number[], item: Raw): number { void late(items, item); return item.price; }
