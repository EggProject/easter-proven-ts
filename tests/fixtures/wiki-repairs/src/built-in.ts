import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function side(area: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const root = Math.sqrt(area);
  if (!Number.isFinite(root) || root < 0) {
    throw new RangeError("no root");
  }
  return root;
}
