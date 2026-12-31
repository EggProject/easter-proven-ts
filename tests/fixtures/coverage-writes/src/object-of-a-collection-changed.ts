import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

interface Priced {
  price: number;
}

export function added(items: Set<Item>): void {
  const item: Priced = { price: 1 };
  item.price = 2;
  items.add(item);
}

export function changedWrong(items: Set<Item>): void {
  const item: Priced = { price: 1 };
  items.add(item);
  item.price = -1;
}
