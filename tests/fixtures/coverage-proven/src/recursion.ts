import type { NonNegative } from "@easter-proven-ts/types";

export function countDown(remaining: NonNegative): NonNegative {
  return remaining < 1 ? 0 : countDown(remaining - 1);
}

export function countDownWrong(remaining: NonNegative): NonNegative {
  return remaining <= 0 ? 0 : countDownWrong(remaining - 1);
}
