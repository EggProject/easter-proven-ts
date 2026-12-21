import type { NonNegative } from "@easter-proven-ts/types";

export function root(value: NonNegative): NonNegative {
  return Math.sqrt(value);
}
