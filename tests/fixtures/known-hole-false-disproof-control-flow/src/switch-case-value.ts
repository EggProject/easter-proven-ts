import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fiveOrZero(count: number): PositiveOrZeroNumber {
  switch (count) {
    case 5:
      return count;
    default:
      return 0;
  }
}
