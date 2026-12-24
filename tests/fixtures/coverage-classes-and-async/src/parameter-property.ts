import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  constructor(readonly price: PositiveOrZeroNumber) {}
}
export function made(): Item {
  return new Item(1);
}
export function madeWrong(): Item {
  return new Item(-1);
}
