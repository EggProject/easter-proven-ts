import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf(kind: string): PositiveOrZeroNumber {
  let price = 0;
  switch (kind) {
    case "tea":
      price = 2;
      break;
    default:
      price = 1;
  }
  return price;
}
