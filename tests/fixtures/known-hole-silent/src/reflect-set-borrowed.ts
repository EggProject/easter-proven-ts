import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  price: NonNegative;
}

export function spoil(item: Item): void {
  Reflect.set(item, "price", -1);
}
