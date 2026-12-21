import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function frozen(price: NonNegative): Item {
  return Object.freeze({ price });
}
