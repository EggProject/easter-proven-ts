import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

const kept: readonly number[] = [1];

export function changed(item: Item): void {
  if (kept[5] === undefined) {
    item.price = 1;
  }
}

export function changedWrong(item: Item): void {
  if (kept[5] === undefined) {
    item.price = -1;
  }
}
