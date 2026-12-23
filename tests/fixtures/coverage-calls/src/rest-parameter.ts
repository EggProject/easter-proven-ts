import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function count(...values: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return values.length;
}

export function countTwo(): PositiveOrZeroNumber {
  return count(1, 2);
}

export function countTwoWrong(): PositiveOrZeroNumber {
  return count(1, -2);
}
