import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  price: NonNegative;
}

export function spoil(item: Item): void {
  Object.assign(item, { price: -1 });
}
