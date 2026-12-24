import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(source: readonly number[]): PositiveOrZeroNumber {
  let total: number = 1;
  [total = 0] = source;
  return total;
}
