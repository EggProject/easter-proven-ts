import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function countDown(remaining: PositiveOrZeroInteger): PositiveOrZeroNumber {
  return remaining < 1 ? 0 : countDown(remaining - 1);
}

export function countDownWrong(remaining: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return remaining <= 0 ? 0 : countDownWrong(remaining - 1);
}
