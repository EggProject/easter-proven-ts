import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
declare function supply(): Supplied;
class Supplied {
  supplied(item: Item): number {
    return item.price;
  }
}
export function fromOutside(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const price = supply().supplied(item);
  return item.price - 5;
}
