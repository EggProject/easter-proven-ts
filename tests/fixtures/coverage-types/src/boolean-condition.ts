import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priced(isFree: boolean): PositiveOrZeroNumber {
  return isFree ? 0 : 1;
}
export function pricedWrong(isFree: boolean): PositiveOrZeroNumber {
  return isFree ? -1 : 1;
}
