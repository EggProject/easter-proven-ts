import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Map<string, number>, total: Raw): number { const price: number = items.getOrInsertComputed("tea", (): number => total.price); total.price += 1; return price; }
