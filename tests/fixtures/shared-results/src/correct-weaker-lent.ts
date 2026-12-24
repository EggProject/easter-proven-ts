import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function same(item: Item): Item { return item; }
export function spoil(raw: Raw): void { raw.price = -1; }
export function keep(item: Item): void { item.price = 2; }
export function reset(raw: Raw): void { raw.price = 1; }
export interface Order { item: Item }
export function use(): number { const item: Item = { price: 1 }; reset(item); return item.price; }
