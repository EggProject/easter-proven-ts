import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Held {
  inner: () => void;
}
const all: Held[] = [];
function keep(held: Held): void {
  all.push(held);
}
function make(item: Item): void {
  function inner(): void {
    item.price = 0;
  }
  keep({ inner });
}
export function use(): number {
  const item: Item = { price: 5 };
  make(item);
  return item.price;
}
