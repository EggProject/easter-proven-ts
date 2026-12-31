import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: number;
}

export function changed(item: Item, counts: number[], index: number): PositiveOrZeroNumber {
  if (!(item.price >= 0 && item.price < 9)) {
    return 1;
  }
  counts[index] = -1;
  return item.price;
}
export function changedWrong(counts: number[], index: number): PositiveOrZeroNumber {
  const first: number | undefined = counts[0];
  if (first === undefined || !(first >= 0 && first < 9)) {
    return 1;
  }
  counts[index] = -1;
  return counts[0] ?? 1;
}
