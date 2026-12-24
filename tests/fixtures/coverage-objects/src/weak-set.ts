import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(key: object): PositiveOrZeroNumber {
  const seen = new WeakSet<object>();
  seen.add(key);
  seen.delete(key);
  return seen.has(key) ? -1 : 1;
}
