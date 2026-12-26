import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function same(item: Item): Item { return item; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function keep(item: Item): void { item.price = 2; }
export function use(raw: Item): PositiveOrZeroNumber { const item = same(raw); spoil(raw); const result = item.price; raw.price = 1; return result; }
