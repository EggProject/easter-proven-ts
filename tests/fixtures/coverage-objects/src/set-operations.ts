import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(first: ReadonlySet<number>, second: ReadonlySet<number>): PositiveOrZeroNumber {
  return first.union(second).size + first.intersection(second).size + first.difference(second).size + first.symmetricDifference(second).size;
}
export function tested(): PositiveOrZeroNumber {
  const one = new Set([1]);
  return one.isSubsetOf(one) && one.isSupersetOf(one) && !one.isDisjointFrom(one) ? 1 : -1;
}
