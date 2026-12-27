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
class Harmless {
  constructor(given: Item) {}
}
class Lower {
  constructor(given: Item) {
    given.price = 0;
  }
}
const made: typeof Harmless = Lower;
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  new made(item);
  return item.price - 5;
}
