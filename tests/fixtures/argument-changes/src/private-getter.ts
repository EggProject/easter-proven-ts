import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Box {
  #held: Item;
  constructor(item: Item) {
    this.#held = item;
  }
  get held(): Item {
    return this.#held;
  }
}
function f(item: Item): void {
  new Box(item).held.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
