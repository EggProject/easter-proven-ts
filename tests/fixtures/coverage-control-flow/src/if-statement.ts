import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function absolute(value: number): PositiveOrZeroNumber {
  if (Number.isFinite(value) && value > 0) {
    return value;
  } else {
    return 0;
  }
}
export function absoluteWrong(value: number): PositiveOrZeroNumber {
  if (Number.isFinite(value) && value > 0) {
    return -value;
  } else {
    return 0;
  }
}
