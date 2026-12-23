import type { NonNegative } from "@easter-proven-ts/types";

export function lastDigit(amount: NonNegative): NonNegative {
  return amount % 10 >= 0 && amount % 10 < 10 ? amount % 10 : 0;
}
