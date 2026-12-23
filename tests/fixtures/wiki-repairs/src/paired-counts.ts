import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function pairedCounts(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 0;
  for (const value of values) {
    if (value === value) {
      up = up + 1;
      down = down + 1;
    }
  }
  const difference = up - down;
  if (!Number.isFinite(difference) || difference < 0) {
    throw new RangeError("down passed up");
  }
  return difference;
}
