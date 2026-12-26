import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Item = { price: 1 };
function store(item: Item): void {
  ({ kept } = { kept: item });
}
export function use(): number {
  const item: Item = { price: 5 };
  store(item);
  kept.price = 1;
  return item.price;
}
