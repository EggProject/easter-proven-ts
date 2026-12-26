import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  const o = {
    item,
    clear(): void {
      this.item.price = 0;
    },
  };
  const run = { go: o.clear.bind(o) };
  run.go();
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
