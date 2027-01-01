import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function readerOf(price: number): () => number {
  return (): number => price;
}
export function wrong(item: Item): void {
  let last: number = 1;
  readerOf((last = -1))();
  item.price = last;
}
export function correct(item: Item): void {
  let last: number = -1;
  readerOf((last = 1))();
  item.price = last;
}
