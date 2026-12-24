import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rooted(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.cbrt(value);
}
export function length(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.hypot(Math.min(value, 100), 1);
}
export function powered(): PositiveOrZeroNumber {
  return Math.pow(2, 3) + Math.exp(0) + Math.expm1(0);
}
