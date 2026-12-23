import type { PositiveInteger } from "@easter-proven-ts/types";

export function addOne(quantity: PositiveInteger): number {
  return quantity + 1;
}

export function addToCart(quantity: PositiveInteger): PositiveInteger {
  const next = addOne(quantity);
  if (!Number.isInteger(next) || next <= 0 || next > 100) {
    throw new RangeError("at most 100 items can be ordered");
  }
  return next;
}
