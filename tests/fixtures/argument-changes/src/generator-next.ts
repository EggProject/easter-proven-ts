import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function* g(): Generator<number, void, Item> {
  const got = yield 1;
  got.price = 0;
}
function f(item: Item): void {
  const run = g();
  run.next();
  run.next(item);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
