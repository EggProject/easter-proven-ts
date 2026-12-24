import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(count: bigint): PositiveOrZeroNumber {
  return count > 0n || count <= 0n ? 1 : -1;
}
