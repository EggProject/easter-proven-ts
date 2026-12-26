import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Plain {
  price: number;
}
const kept: Plain[] = [];
export function split(items: Plain[]): Plain[] {
  const found: Plain[] = [];
  for (const item of items) {
    if (item.price > 3) {
      kept.push(item);
    } else {
      found.push(item);
    }
  }
  return found;
}
