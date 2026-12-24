import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function counted(): PositiveOrZeroNumber {
  return counted.length;
}
export function named(): NonEmptyString {
  return named.name;
}
export function source(): NonEmptyString {
  return named.toString();
}
