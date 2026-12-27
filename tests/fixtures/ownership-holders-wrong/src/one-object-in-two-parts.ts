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

export function both(item: Item): Pair {
  return { draft: item, product: item };
}

export function use(): PositiveOrZeroNumber {
  const pair = both({ price: 1 });
  pair.draft.price = -1;
  return pair.product.price;
}
