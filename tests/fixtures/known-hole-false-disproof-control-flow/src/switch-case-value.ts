import type { NonNegative } from "@easter-proven-ts/types";

export function fiveOrZero(count: number): NonNegative {
  switch (count) {
    case 5:
      return count;
    default:
      return 0;
  }
}
