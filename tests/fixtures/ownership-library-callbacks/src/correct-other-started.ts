import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function wait(): Promise<number> { return 1; }
async function first(item: Raw): Promise<number> { await wait(); item.price = -1; return 1; }
async function read(item: Raw): Promise<number> { await wait(); return item.price; }
export async function use(item: Raw, other: Raw): Promise<void> { await Promise.all([Promise.all([first(item)]), read(other)]); await Promise.all([Promise.all([read(item)]), read(item)]); }
