import type { NonNegative } from "@easter-proven-ts/types";

export function firstAbove(prices: readonly NonNegative[], limit: NonNegative): NonNegative {
  for (const price of prices) {
    if (price > limit) {
      return price;
    }
  }
  return 0;
}
