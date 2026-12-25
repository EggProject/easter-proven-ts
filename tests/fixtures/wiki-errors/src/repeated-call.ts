import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function height(angle: number): PositiveOrZeroNumber {
  return Math.sin(angle) >= 0 && Math.sin(angle) <= 1 ? Math.sin(angle) : 0;
}
