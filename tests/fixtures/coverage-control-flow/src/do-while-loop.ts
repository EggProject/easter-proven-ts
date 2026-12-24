import type { PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

export function counted(limit: PositiveInteger): PositiveOrZeroNumber {
  let count = 0;
  do {
    count += 1;
  } while (count < limit);
  return count;
}
export function countedWrong(limit: PositiveInteger): PositiveOrZeroNumber {
  let count = 1;
  do {
    count -= 2;
  } while (count > limit);
  return count;
}
