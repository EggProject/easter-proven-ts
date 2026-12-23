import type { NonNegative } from "@easter-proven-ts/types";

export function side(area: NonNegative): NonNegative {
  const root = Math.sqrt(area);
  if (!Number.isFinite(root) || root < 0) {
    throw new RangeError("no root");
  }
  return root;
}
