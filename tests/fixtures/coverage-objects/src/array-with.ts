import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function replacedFirst(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.length > 0 ? prices.with(0, 0) : [];
}
