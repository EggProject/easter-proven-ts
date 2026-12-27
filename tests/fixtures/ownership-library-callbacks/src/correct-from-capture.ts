import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Raw[], total: Raw): number { const all: number[] = Array.from(items, (item: Raw): number => item.price + total.price); total.price += 1; return all.length; }
