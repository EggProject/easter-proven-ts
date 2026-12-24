import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
interface ItemConstructor {
  new (price: PositiveOrZeroNumber): Item;
}
export function made(constructor: ItemConstructor): PositiveOrZeroNumber {
  return new constructor(1).price;
}
export function madeWrong(constructor: ItemConstructor): PositiveOrZeroNumber {
  return new constructor(-1).price;
}
