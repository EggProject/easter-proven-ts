import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Fixed {
  readonly amount: PositiveOrZeroNumber;
}

interface Free {
  readonly free: true;
}

export function amountOf(value: Fixed | Free): PositiveOrZeroNumber {
  return "amount" in value ? value.amount : 0;
}
