import type { NonNegative } from "@easter-proven-ts/types";

function isNonNegative(value: number): value is NonNegative {
  return Number.isFinite(value) && value >= 0;
}

export function guarded(value: number): NonNegative {
  return isNonNegative(value) ? value : 0;
}
