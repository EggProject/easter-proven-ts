import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Pair {
  readonly draft: { price: number };
  readonly product: Item;
}

export function both(item: Item): Pair {
  return { draft: { price: item.price }, product: item };
}

export function bothWrong(item: Item): Pair {
  return { draft: item, product: item };
}
