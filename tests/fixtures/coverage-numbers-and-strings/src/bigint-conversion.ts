import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fromBigInt(value: bigint): PositiveOrZeroNumber {
  return Number(value);
}
