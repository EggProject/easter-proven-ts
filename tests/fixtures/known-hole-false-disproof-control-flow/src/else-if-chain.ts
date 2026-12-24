import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function absolute(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  } else if (value < 0) {
    return -value;
  }
  return value;
}
