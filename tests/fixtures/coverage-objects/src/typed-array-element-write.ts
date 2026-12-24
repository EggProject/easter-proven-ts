import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function written(): PositiveOrZeroNumber {
  const bytes = new Uint8Array(1);
  bytes[0] = 257;
  return 1 - bytes[0];
}
