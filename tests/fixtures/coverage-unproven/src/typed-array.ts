import type { NonNegative } from "@easter-proven-ts/types";

export function firstByte(bytes: Uint8Array): NonNegative {
  return bytes[0] ?? 0;
}
