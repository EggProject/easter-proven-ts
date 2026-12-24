import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spoiled(prices: Set<PositiveOrZeroNumber>): void {
  prices.add(-1);
}
