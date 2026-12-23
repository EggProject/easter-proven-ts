import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function amountOrZero(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
  } catch {
    return 0;
  }
  return amount;
}
