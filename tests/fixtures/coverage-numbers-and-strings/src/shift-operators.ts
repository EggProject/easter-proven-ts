import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function unsigned(value: number): PositiveOrZeroNumber {
  return value >>> 0;
}
