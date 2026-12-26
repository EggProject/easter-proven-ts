import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function keep(item: Raw): number { saved.push(item); return 1; }
function check(value: number): void { if (value > 3) { throw new Error("x"); } }
async function wait(): Promise<number> { return 1; }
async function late(value: number, item: Raw): Promise<number> { try { if (value > 1) { return await wait(); } } finally { item.price = -1; } return 1; }
export function use(value: number, item: Raw): number { void late(value, item); return item.price; }
