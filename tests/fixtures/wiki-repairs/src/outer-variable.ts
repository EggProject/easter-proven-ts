import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const minimumFee = 5;

export function feeOf(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return amount > 100 ? 0 : minimumFee;
}
