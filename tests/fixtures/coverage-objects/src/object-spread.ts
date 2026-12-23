import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}

export function discounted(item: Item): Item {
  return { ...item, price: 0 };
}

export function discountedWrong(item: Item): Item {
  return { ...item, price: -1 };
}
