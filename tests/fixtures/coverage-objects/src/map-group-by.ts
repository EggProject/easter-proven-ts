import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const groups = Map.groupBy(prices, (price: PositiveOrZeroNumber): string => (price > 1 ? "high" : "low"));
  const high = groups.get("high");
  return high === undefined ? 0 : high.length;
}
export function countedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const groups = Map.groupBy(prices, (price: PositiveOrZeroNumber): string => (price > 1 ? "high" : "low"));
  const high = groups.get("high");
  return high === undefined ? 0 : high.length - 2;
}
