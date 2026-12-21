import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  price: NonNegative;
}

export function defined(item: Item): NonNegative {
  Object.defineProperty(item, "price", { value: 1 });
  return item.price;
}
