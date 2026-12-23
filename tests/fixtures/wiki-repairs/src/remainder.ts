import type { NonNegative } from "@easter-proven-ts/types";

export function lastDigit(amount: NonNegative): NonNegative {
  const digit = amount % 10;
  return digit >= 0 && digit < 10 ? digit : 0;
}
