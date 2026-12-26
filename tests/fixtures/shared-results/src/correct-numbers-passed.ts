import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function add(numbers: number[]): void { numbers.push(-1); }
export function use(prices: PositiveNumber[]): PositiveOrZeroNumber {
  add(prices.filter((each: PositiveNumber): boolean => each > 3)); let total: PositiveOrZeroNumber = 0; for (const each of prices) { total = each; } return total; }
