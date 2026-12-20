import type { NonNegative } from "@ts-contracts/types";

export function noReturnType(x: NonNegative) {
  return x;
}

function noParamType(x): NonNegative {
  return x;
}

export const arrowNoTypes = (a: NonNegative) => a;

class Cart {
  total(price: NonNegative) {
    return price;
  }
}

export const ok = (a: NonNegative): NonNegative => a;
export { Cart, noParamType };
