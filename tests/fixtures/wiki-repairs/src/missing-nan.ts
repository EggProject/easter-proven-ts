import type { NonNegative } from "@easter-proven-ts/types";

export function checkedAmount(amount: number): NonNegative {
  if (!Number.isFinite(amount) || amount < 0) {
    throw new RangeError("invalid amount");
  }
  return amount;
}
