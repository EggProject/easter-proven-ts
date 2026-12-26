import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Named {
  named(item: Item): void {}
}
class Computed extends Named {
  override ["named"](item: Item): void {
    item.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const named: Named = new Computed();
  const item: Item = { price: 5 };
  named.named(item);
  return item.price - 5;
}
