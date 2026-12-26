import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function touch(box: Raw): void { box.price = 5; }
export function use(prices: readonly PositiveNumber[], box: Raw): PositiveOrZeroNumber {
  const items = prices.map((each: PositiveNumber): Item => ({ price: each })); touch(box); let total: PositiveOrZeroNumber = 0; for (const item of items) { total = item.price; } return total; }
