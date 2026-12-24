import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(...values: [PositiveOrZeroNumber, PositiveOrZeroNumber]): PositiveOrZeroNumber {
  return values[0];
}
