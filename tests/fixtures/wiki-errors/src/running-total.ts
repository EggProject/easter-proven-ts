import type { NonNegative } from "@easter-proven-ts/types";

export function totalOf(prices: readonly NonNegative[]): NonNegative {
  let total = 0;
  for (const price of prices) {
    total = total + price;
  }
  return total;
}
