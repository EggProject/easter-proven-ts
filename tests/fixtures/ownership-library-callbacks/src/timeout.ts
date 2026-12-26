import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(total: Raw): number { setTimeout((): void => { total.price = -1; }, 1); return total.price; }
