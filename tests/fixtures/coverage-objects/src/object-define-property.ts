import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function defined(item: Item): PositiveOrZeroNumber {
  Object.defineProperty(item, "price", { value: 1 });
  return item.price;
}
