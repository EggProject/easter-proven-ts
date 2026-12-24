import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function log(raw: Raw): void { raw.price = 1; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function use(items: Item[], raw: Raw): PositiveOrZeroNumber { const big = items.map((item: Item): Item => item); if (big.length < 3) { return 0; } log(raw); return big.length - 3; }
