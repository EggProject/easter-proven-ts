import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function anyPrice(prices: ReadonlySet<PositiveOrZeroNumber>): PositiveOrZeroNumber {
  for (const price of prices) {
    return price;
  }
  return 0;
}
