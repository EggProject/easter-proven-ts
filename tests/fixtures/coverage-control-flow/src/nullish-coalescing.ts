import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function orZero(value: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber {
  return value ?? 0;
}
