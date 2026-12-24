import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function total(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.sumPrecise([Math.min(value, 100), 1]);
}
