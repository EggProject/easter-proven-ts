import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: ReadonlyMap<string, number>, names: ReadonlySet<string>): PositiveOrZeroNumber {
  return [...prices[Symbol.iterator]()].length + [...names[Symbol.iterator]()].length;
}
