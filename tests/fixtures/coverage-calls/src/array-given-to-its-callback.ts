import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function countWrong(items: Item[]): PositiveOrZeroNumber {
  items.forEach((_item: Item, index: number, all: { price: number }[]): void => {
    all[index] = { price: -1 };
  });
  return items.length;
}
export function count(items: Item[]): PositiveOrZeroNumber {
  items.forEach((_item: Item, index: number, all: Item[]): void => {
    all[index] = { price: 1 };
  });
  return items.length;
}
