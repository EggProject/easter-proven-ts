import type { PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

export function counted(limit: PositiveInteger): PositiveOrZeroNumber {
  let total = 0;
  for (let index = 0; index < limit; index += 1) {
    total = index;
  }
  return total;
}
export function countedWrong(limit: PositiveInteger): PositiveOrZeroNumber {
  let total = 0;
  for (let index = 0; index < limit; index += 1) {
    total = -1;
  }
  return total;
}
