import type { PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

export function counted(limit: PositiveInteger): PositiveOrZeroNumber {
  let count = 0;
  while (count < limit) {
    count += 1;
  }
  return count;
}
export function countedWrong(limit: PositiveInteger): PositiveOrZeroNumber {
  let count = 0;
  while (count < limit) {
    count -= 1;
    if (count < -3) {
      return count;
    }
  }
  return count;
}
