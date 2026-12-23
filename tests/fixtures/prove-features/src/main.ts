import type { NonEmptyString, PositiveOrZeroNumber, Percent, PositiveInteger } from "@easter-proven-ts/types";

export function clampPercent(percent: Percent, extra: PositiveOrZeroNumber): Percent {
  const sum = percent + extra;
  if (sum > 100) {
    return 100;
  }
  return sum;
}

export function lineTotal(price: PositiveOrZeroNumber, quantity: PositiveInteger): PositiveOrZeroNumber {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

export function cartTotal(firstPrice: PositiveOrZeroNumber, firstQuantity: PositiveInteger, secondPrice: PositiveOrZeroNumber, secondQuantity: PositiveInteger): PositiveOrZeroNumber {
  const first = lineTotal(firstPrice, firstQuantity);
  const second = lineTotal(secondPrice, secondQuantity);
  const sum = first + second;
  if (sum === Infinity) {
    throw new RangeError("cart total too large");
  }
  return sum;
}

export function roundedCents(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const cents = Math.round(amount * 100);
  if (cents === Infinity) {
    throw new RangeError("amount too large");
  }
  return cents / 100;
}

export function biggerQuantity(left: PositiveInteger, right: PositiveInteger): PositiveInteger {
  return Math.max(left, right);
}

export function nextQuantity(quantity: PositiveInteger): PositiveInteger {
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
export function addQuantity(quantity: PositiveInteger, more: PositiveInteger): PositiveInteger {
  const sum = quantity + more;
  if (sum > 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return sum;
}
