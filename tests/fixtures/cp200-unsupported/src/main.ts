import type { NonNegative, PositiveInt } from "@easter-proven-ts/types";

export function isBulk(quantity: PositiveInt): boolean {
  return quantity > 10;
}

export function lineTotal(price: NonNegative, quantity: PositiveInt): NonNegative {
  return isBulk(quantity) ? price * quantity * 0.9 : price * quantity;
}

export function sumTo(limit: PositiveInt): NonNegative {
  let total = 0;
  for (let index = 1; index <= limit; index++) {
    total = total + index;
  }
  return total;
}
