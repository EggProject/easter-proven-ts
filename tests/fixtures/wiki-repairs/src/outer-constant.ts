import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function feeOf(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const minimumFee = 5;
  return amount > 100 ? 0 : minimumFee;
}
