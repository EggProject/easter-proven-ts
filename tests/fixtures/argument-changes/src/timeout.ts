import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let run: (() => void) | undefined;
function later(callback: () => void): void {
  run = callback;
}
function f(item: Item): void {
  later((): void => {
    item.price = 0;
  });
}
function fire(item: Item): void {
  run?.();
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  fire(item);
  return item.price - 5;
}
