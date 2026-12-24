import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const tasks: (() => void)[] = [];
let kept: (() => void)[] = [];
function f(item: Item): void {
  const own: (() => void)[] = [];
  own.push((): void => {
    item.price = 0;
  });
  kept = own;
}
function run(item: Item): void {
  for (const task of kept) {
    task();
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  run(item);
  return item.price - 5;
}
