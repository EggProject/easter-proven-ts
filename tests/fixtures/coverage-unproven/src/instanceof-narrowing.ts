import type { NonNegative } from "@easter-proven-ts/types";

class Fixed {
  constructor(readonly amount: NonNegative) {}
}

export function amountOf(value: Fixed | Date): NonNegative {
  return value instanceof Fixed ? value.amount : 0;
}
