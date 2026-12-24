import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function bounded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.sin(value) + Math.cos(value) + 2;
}
export function tangents(): PositiveOrZeroNumber {
  return Math.tan(0) + Math.asin(0) + Math.acos(1) + Math.atan(0) + Math.atan2(0, 1);
}
