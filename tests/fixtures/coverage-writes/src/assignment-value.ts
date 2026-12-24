import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count = -1;
  return (count = 1);
}
export function changedWrong(): PositiveOrZeroNumber {
  let count = 1;
  return (count = -1);
}
