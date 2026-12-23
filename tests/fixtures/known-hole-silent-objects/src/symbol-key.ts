import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const priceKey: unique symbol = Symbol("price");

interface Item {
  readonly [priceKey]: PositiveOrZeroNumber;
}

export function item(): Item {
  return { [priceKey]: -1 };
}

export function priceOf(): number {
  return item()[priceKey];
}
