import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function created(): Item {
  const item: Item = Object.create(null) as Item;
  item.price = 1;
  return item;
}
