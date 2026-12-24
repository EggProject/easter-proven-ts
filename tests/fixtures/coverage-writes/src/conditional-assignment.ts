import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: number | undefined): PositiveOrZeroNumber {
  let last: number = 1;
  const kept = value ?? (last = 2);
  return kept > 0 ? last : 1;
}
export function changedWrong(): PositiveOrZeroNumber {
  let last: number = 1;
  const kept = last > 0 ? (last = -1) : 0;
  return kept < 0 ? last : 1;
}
