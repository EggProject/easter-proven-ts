import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
function each(item: Item): void {
  [1, 2].forEach(function (this: Plain): void {
    saved.push(this);
  }, item);
}
export function given(item: Item): PositiveOrZeroNumber {
  each(item);
  spoil();
  return item.price;
}
export function first(item: Item): PositiveOrZeroNumber {
  const last = [1, 2].reduce((all: Plain, one: number): Plain => {
    saved.push(all);
    return { price: one };
  }, item);
  spoil();
  return item.price;
}
