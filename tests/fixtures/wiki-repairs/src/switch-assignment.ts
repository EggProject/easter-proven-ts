import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(kind: string): NonNegative {
  switch (kind) {
    case "tea":
      return 2;
    default:
      return 1;
  }
}
