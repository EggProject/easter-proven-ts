import type { NonNegative } from "@easter-proven-ts/types";

export function amountOrZero(amount: number): NonNegative {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
  } catch {
    return 0;
  }
  return amount;
}
