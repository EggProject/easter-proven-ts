import type { NonEmptyString, NonNegative, PositiveInt } from "@easter-proven-ts/types";

// Float64: (left + right) - right is not always left.
export function roundTrip(left: NonNegative, right: NonNegative): NonNegative {
  const back = left + right - right;
  return back === left ? left : -1;
}

// Adding 0.5 never yields an integer.
export function nextQuantity(quantity: PositiveInt): PositiveInt {
  return quantity + 0.5;
}

export function pick(first: NonEmptyString, second: NonEmptyString): NonEmptyString {
  return first === second ? "" : first;
}
