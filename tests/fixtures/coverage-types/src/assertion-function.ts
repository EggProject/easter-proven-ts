import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function assertPositiveOrZeroNumber(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("negative");
  }
}

export function asserted(value: number): PositiveOrZeroNumber {
  assertPositiveOrZeroNumber(value);
  return value;
}
export function assertWrong(value: number): asserts value is PositiveOrZeroNumber {
  if (value < -10) {
    throw new RangeError("negative");
  }
}
