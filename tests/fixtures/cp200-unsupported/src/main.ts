import type { NonNegative, PositiveInt } from "@easter-proven-ts/types";

export function isBulk(count: PositiveInt): boolean {
  return count > 10;
}

export function lineTotal(price: NonNegative, count: PositiveInt): NonNegative {
  return isBulk(count) ? price * count * 0.9 : price * count;
}

export function sumTo(limit: PositiveInt): NonNegative {
  let total = 0;
  for (let index = 1; index <= limit; index++) {
    total = total + index;
  }
  return total;
}
