import type { NonNegative } from "@easter-proven-ts/types";

export function anyPrice(prices: ReadonlySet<NonNegative>): NonNegative {
  for (const price of prices) {
    return price;
  }
  return 0;
}
