import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function amount(isKnown: boolean): PositiveOrZeroNumber | string {
  return isKnown ? 1 : "unknown";
}
export function amountWrong(isKnown: boolean): PositiveOrZeroNumber | string {
  return isKnown ? -1 : "unknown";
}
