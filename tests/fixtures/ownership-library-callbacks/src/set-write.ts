import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(items: Set<number>, total: Raw): PositiveOrZeroNumber { if (!Number.isFinite(total.price) || total.price < 0) { return 0; } items.forEach((): void => { total.price = -1; }); return total.price; }
