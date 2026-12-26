import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
function same(texts: TemplateStringsArray, item: Item): Item {
  return item;
}
export function made(): Item {
  const item: Item = { price: 1 };
  saved.push({ price: same`${item}`.price });
  return item;
}
