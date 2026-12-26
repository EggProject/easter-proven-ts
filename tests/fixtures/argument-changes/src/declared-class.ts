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
export function use(): PositiveOrZeroNumber {
  const item = { price: 5 };
  const made = new Declared(item);
  return item.price - 5;
}
