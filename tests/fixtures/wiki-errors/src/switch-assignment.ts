import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf(kind: string): NonNegative {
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
