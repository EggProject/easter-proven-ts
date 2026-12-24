import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  static lowest: PositiveOrZeroNumber = 1;
}
export function changed(): void {
  Item.lowest = 1;
}
export function changedWrong(): void {
  Item.lowest = -1;
}
