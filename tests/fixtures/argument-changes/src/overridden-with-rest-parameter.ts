import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Two {
  two(first: Item, second: Item): void {}
}
class Rest extends Two {
  override two(...items: Item[]): void {
    items[1]!.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const other: Item = { price: 1 };
  const user: Two = new Rest();
  const item: Item = { price: 5 };
  user.two(other, item);
  return item.price - 5;
}
