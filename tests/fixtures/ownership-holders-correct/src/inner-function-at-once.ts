import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export function made(): number {
  const item: Item = { price: 1 };
  raise();
  return item.price;
  function raise(): void {
    [2].forEach((step: number): void => {
      item.price = step > 1 ? 3 : 2;
    });
  }
}
