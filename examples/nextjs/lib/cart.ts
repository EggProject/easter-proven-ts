import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

/** Price of one cart line. */
export function lineTotal(price: NonNegative, qty: PositiveInt): NonNegative {
  const total = price * qty;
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
export function addQty(qty: PositiveInt, more: PositiveInt): PositiveInt {
  const sum = qty + more;
  if (sum > 9007199254740991) {
    throw new RangeError("quantity too large");
  }
  return sum;
}

/** Display label of a line. */
export function lineLabel(name: NonEmptyString, qty: PositiveInt): NonEmptyString {
  return qty > 1 ? name + " (multiple)" : name;
}
