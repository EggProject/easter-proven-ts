import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
const kept: Item[] = [];
export function split(items: Item[]): Item[] {
  const found: Item[] = [];
  for (const item of items) {
    found.push(item);
    if (item.price > 3) {
      kept.push(item);
    }
  }
  return found;
}
