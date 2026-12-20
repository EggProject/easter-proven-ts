import type { NonEmptyString, NonNegative, PositiveInt } from "@ts-contracts/types";

// Float64: (a + b) - b is not always a.
export function roundTrip(a: NonNegative, b: NonNegative): NonNegative {
  const back = a + b - b;
  return back === a ? a : -1;
}

// Adding 0.5 never yields an integer.
export function nextQty(q: PositiveInt): PositiveInt {
  return q + 0.5;
}

export function pick(s: NonEmptyString, t: NonEmptyString): NonEmptyString {
  return s === t ? "" : s;
}
