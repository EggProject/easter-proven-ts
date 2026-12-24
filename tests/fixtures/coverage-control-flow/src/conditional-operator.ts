import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function capped(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value > 100 ? 100 : value;
}
export function cappedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value > 100 ? -100 : value;
}
