import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  price: NonNegative;
}

export function created(): Item {
  const item: Item = Object.create(null) as Item;
  item.price = 1;
  return item;
}
