import type { NonNegative } from "@easter-proven-ts/types";

export function firstAbove(prices: readonly NonNegative[], limit: NonNegative): NonNegative {
  let found = 0;
  for (const price of prices) {
    if (price > limit) {
      found = price;
      break;
    }
  }
  return found;
}
