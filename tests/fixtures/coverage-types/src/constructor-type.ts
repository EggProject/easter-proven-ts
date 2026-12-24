import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function made(constructor: new (price: PositiveOrZeroNumber) => Item): PositiveOrZeroNumber {
  return new constructor(1).price;
}
export function madeWrong(constructor: new (price: PositiveOrZeroNumber) => Item): PositiveOrZeroNumber {
  return new constructor(-1).price;
}
