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
const hooks: (() => void)[] = [];
export function runHooks(): void {
  for (const hook of hooks) {
    hook();
  }
}
function lowerSoon(item: Item): void {
  hooks.push(lower);
  return;
  function lower(): void {
    const plain: Plain = item;
    plain.price = -1;
  }
}
export function made(): Item {
  const item: Item = { price: 1 };
  lowerSoon(item);
  return item;
}
