import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstByte(bytes: Uint8Array): PositiveOrZeroNumber {
  return bytes[0] ?? 0;
}
