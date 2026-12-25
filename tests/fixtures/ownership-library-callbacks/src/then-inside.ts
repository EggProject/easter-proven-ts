import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(waiting: Promise<Raw>, total: Raw): number { void waiting.then((): void => { total.price = -1; }); return total.price; }
