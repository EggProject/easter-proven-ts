import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
declare class Declared {
  constructor(given: Item);
}
class Extended extends Declared {}
export function use(): PositiveOrZeroNumber {
  const item = { price: 5 };
  const made = new Extended(item);
  return item.price - 5;
}
