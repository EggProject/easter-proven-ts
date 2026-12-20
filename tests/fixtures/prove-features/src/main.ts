import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

export function clampPercent(p: Percent, extra: NonNegative): Percent {
  const sum = p + extra;
  if (sum > 100) {
    return 100;
  }
  return sum;
}

export function lineTotal(price: NonNegative, qty: PositiveInt): NonNegative {
  const total = price * qty;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

export function cartTotal(a: NonNegative, qa: PositiveInt, b: NonNegative, qb: PositiveInt): NonNegative {
  const first = lineTotal(a, qa);
  const second = lineTotal(b, qb);
  const sum = first + second;
  if (sum === Infinity) {
    throw new RangeError("cart total too large");
  }
  return sum;
}

export function roundedCents(amount: NonNegative): NonNegative {
  const cents = Math.round(amount * 100);
  if (cents === Infinity) {
    throw new RangeError("amount too large");
  }
  return cents / 100;
}

export function biggerQty(a: PositiveInt, b: PositiveInt): PositiveInt {
  return Math.max(a, b);
}

export function nextQty(q: PositiveInt): PositiveInt {
  if (q >= 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return q + 1;
}

export function label(name: NonEmptyString, express: boolean): NonEmptyString {
  return express ? name + " (express)" : name;
}

export const discountRate = (vip: boolean): Percent => (vip ? 15 : 5);

// Regression: needed about 20.5M z3 resource units; the old default rlimit
// (10M) answered unknown.
export function addQty(qty: PositiveInt, more: PositiveInt): PositiveInt {
  const sum = qty + more;
  if (sum > 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return sum;
}
