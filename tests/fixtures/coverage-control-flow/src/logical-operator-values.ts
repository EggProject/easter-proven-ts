import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value || 1;
}
export function second(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value && 1;
}
