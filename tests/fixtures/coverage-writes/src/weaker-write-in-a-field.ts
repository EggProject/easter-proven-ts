import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function lowered(item: Item): void {
  class Step {
    readonly written: number = ((item as { price: number }).price = -1);
  }
  new Step();
}
export function raised(item: Item): void {
  class Step {
    readonly written: number = ((item as { price: number }).price = 2);
  }
  new Step();
}
