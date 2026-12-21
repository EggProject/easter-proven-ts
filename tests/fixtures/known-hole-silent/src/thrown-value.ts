import type { NonNegative } from "@easter-proven-ts/types";

export function failing(amount: NonNegative): NonNegative {
  if (amount > 100) {
    throw 7;
  }
  return amount;
}
