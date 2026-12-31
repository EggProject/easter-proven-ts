import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spoiled(prices: Set<PositiveOrZeroNumber>): void {
  prices.add(-1);
}

export function spoiledAtFirst(): ReadonlySet<number> {
  return new Set<PositiveOrZeroNumber>([-1]);
}
export function counterpart(prices: Set<PositiveOrZeroNumber>): void {
  prices.add(1);
}
