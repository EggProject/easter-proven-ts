import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function noReturnType(value: PositiveOrZeroNumber) {
  return value;
}

function noParamType(value): PositiveOrZeroNumber {
  return value;
}

export const arrowNoTypes = (value: PositiveOrZeroNumber) => value;

class Cart {
  total(price: PositiveOrZeroNumber) {
    return price;
  }
}

export const ok = (value: PositiveOrZeroNumber): PositiveOrZeroNumber => value;

// Rule 1 covers inline callbacks too.
export const doubled = [1, 2].map((element) => element * 2);
export { Cart, noParamType };
