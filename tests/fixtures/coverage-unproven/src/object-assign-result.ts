import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  price: NonNegative;
}

export function merged(): Item {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item;
}

export function mergedPrice(): NonNegative {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item.price;
}
