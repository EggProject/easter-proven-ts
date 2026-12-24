import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

export function floored(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.floor(value) + (Math.ceil(value) > 0 ? 0 : 0);
}
export function flooredWrong(value: PositiveNumber): PositiveNumber {
  return Math.floor(value);
}
