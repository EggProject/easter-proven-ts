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
const table = { a: (given: Item): void => {} };
const key: string = "a";
(table as Record<string, (given: Item) => void>)[key] = lower;
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  table.a(item);
  return item.price - 5;
}
