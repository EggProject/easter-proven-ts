import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
namespace Low {
  export let kept: Item = { price: 1 };
  export function keep(item: Item): void {
    kept = item;
  }
  export function touch(item: Item): void {
    kept.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  Low.keep(item);
  Low.touch(item);
  return item.price - 5;
}
