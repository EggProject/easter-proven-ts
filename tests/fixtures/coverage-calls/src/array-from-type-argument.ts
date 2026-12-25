import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function arrayFrom(): readonly number[] {
  return Array.from<PositiveOrZeroNumber>([-1]);
}
