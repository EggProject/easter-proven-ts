import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count = -1;
  count++;
  ++count;
  return count;
}
export function changedWrong(): PositiveOrZeroNumber {
  let count = 1;
  count--;
  --count;
  return count;
}
