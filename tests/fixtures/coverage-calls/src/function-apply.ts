import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function double(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value / 2;
}

export function applied(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return double.apply(undefined, [value]);
}
export function appliedWrong(): PositiveOrZeroNumber {
  return double.apply(undefined, [-1]);
}
