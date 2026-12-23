import type { NonNegative } from "@easter-proven-ts/types";

interface Fixed {
  readonly amount: NonNegative;
}

interface Free {
  readonly free: true;
}

export function amountOf(value: Fixed | Free): NonNegative {
  return "amount" in value ? value.amount : 0;
}
