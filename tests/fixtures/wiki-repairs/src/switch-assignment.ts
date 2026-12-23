import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(kind: string): PositiveOrZeroNumber {
  switch (kind) {
    case "tea":
      return 2;
    default:
      return 1;
  }
}
