import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function total(first: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(first, 100) + 1;
}
export function totalWrong(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return first + second;
}
