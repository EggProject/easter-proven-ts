import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count = 2;
  count **= 2;
  return count;
}
