import type { NonNegative } from "@easter-proven-ts/types";

export function now(): NonNegative {
  return Date.now();
}
