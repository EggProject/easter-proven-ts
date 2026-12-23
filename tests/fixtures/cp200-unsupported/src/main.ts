import type { PositiveInteger, PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function isBulk(quantity: PositiveInteger): boolean {
  return quantity > 10;
}

export function lineTotal(price: PositiveOrZeroNumber, quantity: PositiveInteger): PositiveOrZeroNumber {
  return isBulk(quantity) ? price * quantity * 0.9 : price * quantity;
}

// index has no upper bound, so total + index can become Infinity.
export function sumTo(limit: PositiveNumber): PositiveOrZeroNumber {
  let total = 0;
  for (let index = 1; index <= limit; index++) {
    total = total + index;
  }
  return total;
}
