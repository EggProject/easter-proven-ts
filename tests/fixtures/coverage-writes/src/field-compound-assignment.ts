import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function changed(item: Item): void {
  item.price *= 0;
}
export function changedWrong(item: Item): void {
  item.price -= 1;
}
export function multipliedWrong(item: Item): void {
  item.price *= -1;
}
