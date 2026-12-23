import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function low(range: readonly [PositiveOrZeroNumber, PositiveOrZeroNumber]): PositiveOrZeroNumber {
  return range[0];
}

export function lowWrong(range: readonly [PositiveOrZeroNumber, PositiveOrZeroNumber]): PositiveOrZeroNumber {
  return range[0] - 1;
}
