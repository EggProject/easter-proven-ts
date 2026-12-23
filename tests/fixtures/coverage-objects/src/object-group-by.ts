import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function cheapCount(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const groups = Object.groupBy(prices, (price: PositiveOrZeroNumber): string => (price < 10 ? "cheap" : "dear"));
  return groups["cheap"]?.length ?? 0;
}
