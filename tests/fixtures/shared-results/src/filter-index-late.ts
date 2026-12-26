import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
export function use(numbers: number[]): PositiveOrZeroNumber {
  const copy = numbers.filter((each: number): boolean => each < 5); numbers.fill(1); if (copy.length < 1) { return 0; }
  if (numbers.every((each: number): boolean => each > 0 && each < 5)) { return copy[0]; } return 0; }
