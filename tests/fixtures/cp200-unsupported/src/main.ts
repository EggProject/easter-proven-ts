import type { NonNegative, PositiveInt } from "@ts-contracts/types";

export function isBulk(qty: PositiveInt): boolean {
  return qty > 10;
}

export function lineTotal(price: NonNegative, qty: PositiveInt): NonNegative {
  return isBulk(qty) ? price * qty * 0.9 : price * qty;
}

export function sumTo(n: PositiveInt): NonNegative {
  let total = 0;
  for (let i = 1; i <= n; i++) {
    total = total + i;
  }
  return total;
}
