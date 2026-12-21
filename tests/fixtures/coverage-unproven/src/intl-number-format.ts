import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

export function label(amount: NonNegative): NonEmptyString {
  return "$" + new Intl.NumberFormat("en-US").format(amount);
}

export function labelUnprefixed(amount: NonNegative): NonEmptyString {
  return new Intl.NumberFormat("en-US").format(amount);
}
