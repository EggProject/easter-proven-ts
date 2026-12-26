import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function log(raw: Raw): void { raw.price = 1; }
export function spoil(raw: Raw): void { raw.price = -1; }
export const shared: Item[] = [{ price: 1 }];
export function touch(): void { for (const item of shared) { item.price = 0; } }
export function use(): PositiveNumber { const big = shared.filter((item: Item): boolean => item.price > 3); const first = big[0]; if (first === undefined || first.price <= 3) { return 1; } touch(); return first.price; }
