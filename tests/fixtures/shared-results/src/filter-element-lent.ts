import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function log(raw: Raw): void { raw.price = 1; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function use(items: Item[]): PositiveOrZeroNumber { const big = items.filter((item: Item): boolean => item.price > 3); const first = big[0]; if (first === undefined) { return 0; } const second = items[1]; if (second === undefined) { return 0; } spoil(second); const result = first.price; second.price = 1; return result; }
