import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function swapped(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let low: number = first;
  let high: number = second;
  if (low > high) {
    [low, high] = [high, low];
  }
  return high - low >= 0 ? low : -1;
}
export function swappedWrong(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let low: number = first;
  let high: number = second;
  if (low > high) {
    [low, high] = [high, low];
  }
  return low - high;
}
