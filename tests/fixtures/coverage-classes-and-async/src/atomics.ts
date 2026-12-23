import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function loaded(counters: Int32Array): PositiveOrZeroNumber {
  const value = Atomics.load(counters, 0);
  return value >= 0 ? value : 0;
}
