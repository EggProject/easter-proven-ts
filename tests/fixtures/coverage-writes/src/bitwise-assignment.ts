import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count: number = value;
  count &= 255;
  count |= 1;
  count ^= 2;
  return count;
}
