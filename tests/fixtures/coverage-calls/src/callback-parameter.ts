import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function apply(change: (value: PositiveOrZeroNumber) => PositiveOrZeroNumber, value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return change(value);
}

export function doubled(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return apply((current: PositiveOrZeroNumber): PositiveOrZeroNumber => current / 2, value);
}

export function doubledWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return apply((current: PositiveOrZeroNumber): PositiveOrZeroNumber => current - 1, value);
}
