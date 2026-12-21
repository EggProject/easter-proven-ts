import type { NonNegative } from "@easter-proven-ts/types";

export function unsigned(value: number): NonNegative {
  return value >>> 0;
}
