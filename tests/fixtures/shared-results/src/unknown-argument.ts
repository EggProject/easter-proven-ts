import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function same(raw: Raw): Item { if (!Number.isFinite(raw.price) || raw.price < 0) { return { price: 0 }; } return raw; }
export function use(text: string): PositiveOrZeroNumber { const raw: Raw = JSON.parse(text); const item = same(raw); raw.price = -1; return item.price; }
