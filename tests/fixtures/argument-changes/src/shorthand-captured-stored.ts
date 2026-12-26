import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Held {
  item: Item;
}
let kept: Held | undefined;
const tasks: (() => void)[] = [];
export function use(): number {
  const item: Item = { price: 5 };
  tasks.push((): void => {
    kept = { item };
  });
  return item.price;
}
