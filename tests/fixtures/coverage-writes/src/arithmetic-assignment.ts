import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count: number = Math.min(value, 10);
  count += 6;
  count -= 2;
  count *= 3;
  count /= 2;
  return count;
}
export function changedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count: number = Math.min(value, 10);
  count += 1;
  count -= 2;
  count *= 3;
  count /= 2;
  return count;
}
