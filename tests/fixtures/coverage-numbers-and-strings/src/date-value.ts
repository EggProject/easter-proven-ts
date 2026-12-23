import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function now(): PositiveOrZeroNumber {
  return Date.now();
}
