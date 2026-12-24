import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(prices: ReadonlyMap<string, PositiveOrZeroNumber>): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (const [, price] of prices) {
    found = price;
  }
  return found;
}
