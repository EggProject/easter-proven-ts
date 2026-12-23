import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lowByte(value: number): PositiveOrZeroNumber {
  return value & 255;
}
