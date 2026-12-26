import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count: number = value;
  count <<= 1;
  count >>= 1;
  count >>>= 1;
  return count;
}

export function changedWrong(
  value: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  let count: number = value;
  count <<= 1;
  return count;
}
