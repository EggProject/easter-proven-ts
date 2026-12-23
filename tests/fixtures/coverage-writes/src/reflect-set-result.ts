import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function reset(): Item {
  const item: Item = { price: 2 };
  Reflect.set(item, "price", 1);
  return item;
}
