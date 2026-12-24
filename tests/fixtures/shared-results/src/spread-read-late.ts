import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: number[]): PositiveOrZeroNumber {
  const copy = [...numbers]; numbers.fill(1); 
  for (const each of copy) { if (numbers.every((other: number): boolean => other > 0 && other < 5)) { return each; } } return 0; }
