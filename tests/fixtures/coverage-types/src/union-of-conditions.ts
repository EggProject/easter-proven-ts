import type { PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

export function amount(isWhole: boolean): PositiveInteger | PositiveOrZeroNumber {
  return isWhole ? 1 : 0.5;
}
export function amountWrong(isWhole: boolean): PositiveInteger | PositiveOrZeroNumber {
  return isWhole ? 1 : -0.5;
}
