import type { PositiveNumber } from "@easter-proven-ts/types";

interface Priced {
  price: PositiveNumber;
}

declare const Base: new () => Priced;

class Item extends Base {}

export function item(): Item {
  return { price: 1 };
}

export function itemWrong(): Item {
  return { price: -1 };
}
