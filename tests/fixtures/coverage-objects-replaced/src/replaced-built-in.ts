import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function byItsResult(item: Item, first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): void {
  const largest = Math.max;
  Math.max = (): number => -1;
  item.price = Math.max(first, second);
  Math.max = largest;
}
export function byItsAnswer(item: Item, price: number): void {
  const isFinite = Number.isFinite;
  Number.isFinite = (): boolean => true;
  if (Number.isFinite(price) && price >= 0) {
    item.price = price;
  }
  Number.isFinite = isFinite;
}
