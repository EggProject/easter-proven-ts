import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function arraySpread(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return [...values];
}
