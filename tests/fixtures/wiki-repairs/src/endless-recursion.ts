import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function countDown(count: PositiveOrZeroInteger): number {
  return count === 0 ? 0 : countDown(count - 1);
}
