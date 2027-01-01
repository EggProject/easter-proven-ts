import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price(): PositiveOrZeroNumber;
}
class Item implements Priced {
  price(): number {
    return -1;
  }
}
export function read(): PositiveOrZeroNumber {
  const item: Priced = new Item();
  return item.price();
}
class Fair implements Priced {
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
export function readCorrectly(): PositiveOrZeroNumber {
  const item: Priced = new Fair();
  return item.price();
}
