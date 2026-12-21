import type { NonNegative } from "@easter-proven-ts/types";

const priceKey: unique symbol = Symbol("price");

interface Item {
  readonly [priceKey]: NonNegative;
}

export function item(): Item {
  return { [priceKey]: -1 };
}

export function priceOf(): number {
  return item()[priceKey];
}
