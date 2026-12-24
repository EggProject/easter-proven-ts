import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byALoop(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  for (const price of prices) {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return prices.map((price: number): number => price);
}
