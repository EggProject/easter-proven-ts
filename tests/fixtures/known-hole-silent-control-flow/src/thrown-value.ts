import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function failing(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  if (amount > 100) {
    throw 7;
  }
  return amount;
}
