import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): void {
  item.price = 0;
}
class Base {
  constructor(item: Item) {}
}
class Lower extends Base {
  constructor(item: Item) {
    super(item);
  }
}
class Other {
  constructor(item: Item) {
    item.price = 0;
  }
}
Object.setPrototypeOf(Lower, Other);
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  new Lower(item);
  return item.price - 5;
}
