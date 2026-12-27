import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
async function pause(): Promise<void> { await Promise.resolve(); }
export async function run(items: Item[]): Promise<PositiveOrZeroNumber> { for (const one of items) { if (one.price === 5) { await pause(); if (one.price !== 5) { return 0; } setTimeout((): void => { one.price = 0; }, 0); } } return 0; }
export async function late(items: Item[]): Promise<PositiveOrZeroNumber> { for (const one of items) { if (one.price === 5) { await pause(); return one.price - 5; } setTimeout((): void => { one.price = 0; }, 0); } return 0; }
