import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function even(count: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return count < 1 ? 1 : odd(count - 1);
}
function odd(count: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return count < 1 ? 0 : even(count - 1);
}
export function evenWrong(count: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return count < 0.5 ? 1 : odd(count - 1);
}
