import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function label(amount: PositiveOrZeroNumber): NonEmptyString {
  return "$" + new Intl.NumberFormat("en-US").format(amount);
}

export function labelUnprefixed(amount: PositiveOrZeroNumber): NonEmptyString {
  return new Intl.NumberFormat("en-US").format(amount);
}

export function labelComparedWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return new Intl.NumberFormat("en-US").format(amount).length > 0 ? -1 : 1;
}
