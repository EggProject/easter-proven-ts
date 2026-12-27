import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
async function wait(): Promise<number> { return 1; }
async function later(item: Raw): Promise<PositiveOrZeroNumber> { await wait(); if (!Number.isFinite(item.price) || item.price < 0) { return 0; } return item.price; }
export async function use(): Promise<PositiveOrZeroNumber> { const item: Raw = { price: 1 }; const promise = later(item); item.price = -1; return promise; }
