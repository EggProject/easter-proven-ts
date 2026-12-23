import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function checkedAmount(amount: number): PositiveOrZeroNumber {
  if (amount < 0) {
    throw new RangeError("invalid amount");
  }
  return amount;
}
