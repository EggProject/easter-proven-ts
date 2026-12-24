import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function fixed(value: PositiveOrZeroNumber): NonEmptyString {
  return value.toFixed(2);
}
export function exponential(value: PositiveOrZeroNumber): NonEmptyString {
  return value.toExponential();
}
export function precise(value: PositiveOrZeroNumber): NonEmptyString {
  return value.toPrecision(3);
}
export function printed(value: PositiveOrZeroNumber): NonEmptyString {
  return value.toString();
}
export function localized(value: PositiveOrZeroNumber): NonEmptyString {
  return value.toLocaleString();
}
