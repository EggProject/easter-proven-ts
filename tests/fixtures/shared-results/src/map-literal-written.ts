import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: number[]): PositiveOrZeroNumber {
  const items = numbers.map((each: number): Raw => ({ price: 5 })); for (const item of items) { item.price = 1; }
  let total: PositiveOrZeroNumber = 0; for (const item of items) { total = item.price - 4; } return total; }
