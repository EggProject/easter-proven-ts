import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let first: number = -1;
  let second: number = -1;
  [first, second] = [1, 2];
  return Math.min(first, second);
}
export function changedWrong(): PositiveOrZeroNumber {
  let first: number = 1;
  let second: number = 1;
  [first, second] = [1, -2];
  return Math.min(first, second);
}
