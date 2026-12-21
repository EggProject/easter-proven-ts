import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: NonNegative;
}

export function discounted(item: Item): Item {
  return { ...item, price: 0 };
}

export function discountedWrong(item: Item): Item {
  return { ...item, price: -1 };
}
