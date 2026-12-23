import type { NonNegative } from "@easter-proven-ts/types";

export function totalOf(prices: readonly NonNegative[]): NonNegative {
  let total = 0;
  for (const price of prices) {
    const next = total + price;
    if (next === Infinity) {
      throw new RangeError("total too large");
    }
    total = next;
  }
  return total;
}
