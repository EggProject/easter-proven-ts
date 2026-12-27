import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Item {
  price: PositiveOrZeroNumber;
}
interface Pair {
  readonly draft: { price: number };
  readonly product: Item;
}
interface SamePair {
  readonly first: Item;
  readonly second: Item;
}

export function both(item: Item): Pair {
  return { draft: { price: item.price }, product: item };
}

export function twice(item: Item): SamePair {
  return { first: item, second: item };
}
