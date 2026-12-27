import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Item = { price: 1 };
function store(source: { kept: Item }): void {
  ({ kept: kept } = source);
}
export function use(): number {
  const source: { kept: Item } = { kept: { price: 5 } };
  store(source);
  kept.price = 1;
  return source.kept.price;
}
