import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export interface Fixed { readonly price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: number[], box: Item): PositiveOrZeroNumber {
  const list = numbers.filter((each: number): boolean => each < box.price && each > -5); box.price = 0;
  let total: PositiveOrZeroNumber = 0; for (const each of list) { if (box.price === 0) { total = 0 - each > 0 ? 0 - each : -1; } } return total; }
