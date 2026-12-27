import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Held {
  item: Item;
}
function make(item: Item): () => Held {
  return (): Held => ({ item });
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const held = make(item);
  held().item.price = 1;
  return item.price - 5;
}
