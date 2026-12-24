import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function floored(value: number): PositiveOrZeroNumber {
  return value >= 0 && value < 1 ? 0.5 - Math.floor(value) : 0;
}
export function flooredWrong(value: PositiveNumber): PositiveNumber {
  return Math.floor(value);
}
export function raised(value: number): PositiveOrZeroNumber {
  return value > -1 && value < 5 ? Math.ceil(value) : 1;
}
export function raisedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value <= 4.5 ? 4.5 - Math.ceil(value) : 0;
}
