import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const later = (item: Item): void => {
  item.price = 0;
};
const all = { later };
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  all.later(item);
  return item.price - 5;
}
