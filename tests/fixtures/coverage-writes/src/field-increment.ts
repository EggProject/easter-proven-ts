import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function changed(item: Item): void {
  item.price++;
}
export function changedWrong(item: Item): void {
  item.price--;
}
