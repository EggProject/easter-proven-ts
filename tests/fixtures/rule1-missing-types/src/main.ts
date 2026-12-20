import type { NonNegative } from "@easter-proven-ts/types";

export function noReturnType(value: NonNegative) {
  return value;
}

function noParamType(value): NonNegative {
  return value;
}

export const arrowNoTypes = (value: NonNegative) => value;

class Cart {
  total(price: NonNegative) {
    return price;
  }
}

export const ok = (value: NonNegative): NonNegative => value;

// Rule 1 covers inline callbacks too.
export const doubled = [1, 2].map((element) => element * 2);
export { Cart, noParamType };
