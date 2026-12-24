import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function between(value: number): PositiveOrZeroNumber {
  return value > 0 && value <= 10 ? value : 0;
}
export function betweenWrong(value: number): PositiveOrZeroNumber {
  return value >= -1 && value < 10 ? value : 0;
}
