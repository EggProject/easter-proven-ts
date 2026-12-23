import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Fixed {
  constructor(readonly amount: PositiveOrZeroNumber) {}
}

export function amountOf(value: Fixed | Date): PositiveOrZeroNumber {
  return value instanceof Fixed ? value.amount : 0;
}
