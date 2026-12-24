import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function computed(): PositiveOrZeroNumber {
  let count: PositiveOrZeroNumber = 1;
  eval("count = -1");
  return count;
}
