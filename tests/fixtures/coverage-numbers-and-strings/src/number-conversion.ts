import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function converted(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Number(value);
}
export function unwrapped(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value.valueOf();
}
