import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

export function largest(): PositiveNumber {
  return Number.MAX_VALUE;
}
export function smallest(): PositiveNumber {
  return Number.MIN_VALUE;
}
export function precision(): PositiveNumber {
  return Number.EPSILON;
}
export function lowestInteger(): PositiveNumber {
  return -Number.MIN_SAFE_INTEGER;
}
export function infinite(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value < Number.POSITIVE_INFINITY && value > Number.NEGATIVE_INFINITY && value !== Number.NaN ? value : -1;
}
