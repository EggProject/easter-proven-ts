import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count: number = -1;
  count = 1;
  return count;
}
export function changedWrong(): PositiveOrZeroNumber {
  let count: number = 1;
  count = -1;
  return count;
}
