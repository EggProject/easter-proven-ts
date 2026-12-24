import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priced(): PositiveOrZeroNumber {
  const isFree = false;
  return isFree ? -1 : 1;
}
export function pricedWrong(): PositiveOrZeroNumber {
  const isFree = true;
  return isFree ? -1 : 1;
}
