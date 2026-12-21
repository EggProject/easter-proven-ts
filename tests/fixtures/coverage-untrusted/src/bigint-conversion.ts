import type { NonNegative } from "@easter-proven-ts/types";

export function fromBigInt(value: bigint): NonNegative {
  return Number(value);
}
