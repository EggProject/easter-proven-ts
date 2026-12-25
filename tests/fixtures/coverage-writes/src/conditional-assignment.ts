import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: number | undefined): PositiveOrZeroNumber {
  let last: number = -1;
  const kept = value ?? (last = 1);
  return value === undefined ? last : 0;
}
export function changedWrong(value: number | undefined): PositiveOrZeroNumber {
  let last: number = 1;
  const kept = value ?? (last = -1);
  return last;
}
export function notChangedWrong(
  value: number | undefined,
): PositiveOrZeroNumber {
  let last: number = -1;
  const kept = value ?? (last = 1);
  return last;
}
