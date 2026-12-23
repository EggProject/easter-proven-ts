import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function squared(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Number.isFinite(value ** 2) ? value ** 2 : 0;
}
