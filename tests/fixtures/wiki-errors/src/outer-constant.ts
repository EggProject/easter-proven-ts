import type { NonNegative } from "@easter-proven-ts/types";

const minimumFee = 5;

export function feeOf(amount: NonNegative): NonNegative {
  return amount > 100 ? 0 : minimumFee;
}
