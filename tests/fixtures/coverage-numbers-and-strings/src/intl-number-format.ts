import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

const amounts = new Intl.NumberFormat("en-US");

export const sharedAmounts: Intl.NumberFormat = new Intl.NumberFormat("en-US");

export function label(amount: PositiveOrZeroNumber): NonEmptyString {
  return "$" + new Intl.NumberFormat("en-US").format(amount);
}

export function labelUnprefixed(amount: PositiveOrZeroNumber): NonEmptyString {
  return new Intl.NumberFormat("en-US").format(amount);
}

export function labelComparedWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return new Intl.NumberFormat("en-US").format(amount).length > 0 ? -1 : 1;
}

export function labelOfConstant(amount: PositiveOrZeroNumber): NonEmptyString {
  return amounts.format(amount);
}

export function labelOfParameterWrong(formatter: Intl.NumberFormat, amount: PositiveOrZeroNumber): NonEmptyString {
  return formatter.format(amount);
}

export function labelOfSharedWrong(amount: PositiveOrZeroNumber): NonEmptyString {
  return sharedAmounts.format(amount);
}
