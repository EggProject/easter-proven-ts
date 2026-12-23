import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function head(values: readonly [PositiveOrZeroNumber, ...string[]]): PositiveOrZeroNumber {
  return values[0];
}

export function headWrong(values: readonly [PositiveOrZeroNumber, ...string[]]): PositiveOrZeroNumber {
  return values[0] - 1;
}
