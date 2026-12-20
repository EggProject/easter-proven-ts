import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

/** Price of one cart line. */
export function lineTotal(price: NonNegative, quantity: PositiveInt): NonNegative {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

/** Subtracts a fixed discount; never goes below zero. */
export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return discount >= total ? 0 : total - discount;
}

/** Takes `rate` percent off the total. */
export function percentOff(total: NonNegative, rate: Percent): NonNegative {
  if (rate === 0) {
    return total;
  }
  const cut = (total * rate) / 100;
  return cut >= total ? 0 : total - cut;
}

/** Rounds to whole cents. */
export function roundCents(amount: NonNegative): NonNegative {
  const cents = Math.round(amount * 100);
  if (cents === Infinity) {
    throw new RangeError("amount too large");
  }
  return cents / 100;
}

/** Adds items to a line. Quantities stay safe integers. */
export function addQuantity(quantity: PositiveInt, more: PositiveInt): PositiveInt {
  const sum = quantity + more;
  if (sum > 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return sum;
}

/** Display label of a line. */
export function lineLabel(name: NonEmptyString, quantity: PositiveInt): NonEmptyString {
  return quantity > 1 ? name + " (multiple)" : name;
}

/** Reads a price from untrusted input (a form field, a query parameter). */
export function parsePrice(value: number): NonNegative {
  if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("invalid price: " + String(value));
  }
  return value;
}

/** Reads a quantity from untrusted input. */
export function parseQuantity(value: number): PositiveInt {
  if (!Number.isInteger(value) || value <= 0) {
    throw new RangeError("invalid quantity: " + String(value));
  }
  return value;
}

/** Reads a discount rate in percent from untrusted input. */
export function parsePercent(value: number): Percent {
  if (!(value >= 0 && value <= 100)) {
    throw new RangeError("invalid percent: " + String(value));
  }
  return value;
}

/** Reads a product name from untrusted input. */
export function parseName(value: string): NonEmptyString {
  if (value.length === 0) {
    throw new RangeError("invalid name: empty");
  }
  return value;
}
