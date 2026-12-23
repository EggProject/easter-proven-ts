import type { NonNegative } from "@easter-proven-ts/types";

export function squared(value: NonNegative): NonNegative {
  return Number.isFinite(value ** 2) ? value ** 2 : 0;
}
