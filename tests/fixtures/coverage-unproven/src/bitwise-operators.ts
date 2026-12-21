import type { NonNegative } from "@easter-proven-ts/types";

export function lowByte(value: number): NonNegative {
  return value & 255;
}
