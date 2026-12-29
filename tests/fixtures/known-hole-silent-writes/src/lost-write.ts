import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function inAField(item: Item): void {
  let last: number = 1;
  class Local {
    readonly price = (last = -1);
  }
  const local = new Local();
  item.price = last;
}
export function inAStaticField(item: Item): void {
  let last: number = 1;
  class Local {
    static readonly price = (last = -1);
  }
  item.price = last;
}
