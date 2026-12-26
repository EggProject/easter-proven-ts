import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): string {
  item.price = 0;
  return "a";
}
interface Named {
  name?: string;
}
function f(item: Item, named: Named): void {
  const { name = lower(item) } = named;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item, {});
  return item.price - 5;
}
