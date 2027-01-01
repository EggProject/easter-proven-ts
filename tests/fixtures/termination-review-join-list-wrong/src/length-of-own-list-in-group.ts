// The Map of the groups gets a list whose length is a getter of the program.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Own extends Array<number> { public override get length(): number { return -1; } }
export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  const groups = Map.groupBy(prices, (price: number): string => (price > 1 ? "high" : "low"));
  groups.set("high", new Own());
  const high = groups.get("high");
  return high === undefined ? 0 : high.length;
}
