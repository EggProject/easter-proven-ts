import type { NonNegative } from "@easter-proven-ts/types";

export function loaded(counters: Int32Array): NonNegative {
  const value = Atomics.load(counters, 0);
  return value >= 0 ? value : 0;
}
