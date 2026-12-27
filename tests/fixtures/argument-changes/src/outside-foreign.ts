import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): void {
  item.price = 0;
}
declare function patch(given: Date): void;
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  patch(item as unknown as Date);
  return item.price - 5;
}
