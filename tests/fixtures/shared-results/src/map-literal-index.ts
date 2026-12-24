import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: number[]): PositiveOrZeroNumber {
  const items = numbers.map((each: number): Raw => ({ price: 5 })); if (items.length < 1) { return 0; } items[0].price = 1; return items[0].price - 4; }
