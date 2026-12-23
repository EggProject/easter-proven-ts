import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function digits(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const result = Math.log10(value + 1);
  return Number.isFinite(result) ? result : 0;
}
