import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function edge(volume: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const root = Math.cbrt(volume);
  if (!Number.isFinite(root) || root < 0) {
    throw new RangeError("no root");
  }
  return root;
}
