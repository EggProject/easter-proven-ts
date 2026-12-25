import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function squared(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Number.isFinite(value ** 2) ? value ** 2 : 0;
}

export function squaredWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value ** 2;
}

export function area(side: number): PositiveOrZeroNumber {
  let result = side;
  result **= 2;
  return Number.isFinite(result) ? result : 0;
}

export function inverseWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value ** -1;
}
