import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count: number = 1;
  count += 3;
  count -= 2;
  count *= 6;
  count /= 3;
  return count === 4 ? 1 : -1;
}
export function changedWrong(): PositiveOrZeroNumber {
  let count: number = 1;
  count += 3;
  count -= 2;
  count *= 6;
  count /= 3;
  return count === 4 ? -1 : 1;
}
