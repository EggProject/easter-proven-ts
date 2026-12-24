import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function total(first: bigint, second: bigint): PositiveOrZeroNumber {
  return first > 0n && second > 0n ? (first + second - 1n > 0n ? 1 : -1) : 0;
}
