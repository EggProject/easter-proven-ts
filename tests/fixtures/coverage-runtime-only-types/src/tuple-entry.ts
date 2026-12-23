import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function width(range: readonly [PositiveOrZeroNumber, PositiveOrZeroNumber]): number {
  return range[1] - range[0];
}
