import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(text: string, total: Raw): PositiveOrZeroNumber { if (!Number.isFinite(total.price) || total.price < 0) { return 0; } text.replace(/a/u, (): string => { total.price = -1; return ""; }); return total.price; }
