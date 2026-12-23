import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function imported(paid: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return paid - 1;
}
