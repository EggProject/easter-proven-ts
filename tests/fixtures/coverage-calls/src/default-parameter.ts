import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function withDefault(amount: PositiveOrZeroNumber = 0): PositiveOrZeroNumber {
  return amount;
}

export function withDefaultWrong(amount: PositiveOrZeroNumber = -1): PositiveOrZeroNumber {
  return amount;
}
