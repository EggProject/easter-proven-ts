import type { NonNegative } from "@easter-proven-ts/types";

export function digits(value: NonNegative): NonNegative {
  const result = Math.log10(value + 1);
  return Number.isFinite(result) ? result : 0;
}
