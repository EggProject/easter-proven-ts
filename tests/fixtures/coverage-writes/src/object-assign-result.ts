import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function merged(): Item {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item;
}

export function mergedPrice(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item.price;
}
