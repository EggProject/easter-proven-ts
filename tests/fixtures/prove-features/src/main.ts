import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@easter-proven-ts/types";

export function clampPercent(percent: Percent, extra: NonNegative): Percent {
  const sum = percent + extra;
  if (sum > 100) {
    return 100;
  }
  return sum;
}

export function lineTotal(price: NonNegative, quantity: PositiveInt): NonNegative {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

export function cartTotal(firstPrice: NonNegative, firstQuantity: PositiveInt, secondPrice: NonNegative, secondQuantity: PositiveInt): NonNegative {
  const first = lineTotal(firstPrice, firstQuantity);
  const second = lineTotal(secondPrice, secondQuantity);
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

export function biggerQuantity(left: PositiveInt, right: PositiveInt): PositiveInt {
  return Math.max(left, right);
}

export function nextQuantity(quantity: PositiveInt): PositiveInt {
  if (quantity >= 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return quantity + 1;
}

export function label(name: NonEmptyString, express: boolean): NonEmptyString {
  return express ? name + " (express)" : name;
}

export const discountRate = (premium: boolean): Percent => (premium ? 15 : 5);

// Regression: needed about 20.5M z3 resource units; the old default rlimit
// (10M) answered unknown.
export function addQuantity(quantity: PositiveInt, more: PositiveInt): PositiveInt {
  const sum = quantity + more;
  if (sum > 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return sum;
}
