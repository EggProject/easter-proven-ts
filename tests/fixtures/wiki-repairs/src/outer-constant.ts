import type { NonNegative } from "@easter-proven-ts/types";

export function feeOf(amount: NonNegative): NonNegative {
  const minimumFee = 5;
  return amount > 100 ? 0 : minimumFee;
}
