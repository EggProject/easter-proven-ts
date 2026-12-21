import type { NonNegative } from "@easter-proven-ts/types";

export function cheapCount(prices: readonly NonNegative[]): NonNegative {
  const groups = Object.groupBy(prices, (price: NonNegative): string => (price < 10 ? "cheap" : "dear"));
  return groups["cheap"]?.length ?? 0;
}
