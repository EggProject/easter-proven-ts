import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastDigit(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return amount % 10 >= 0 && amount % 10 < 10 ? amount % 10 : 0;
}
