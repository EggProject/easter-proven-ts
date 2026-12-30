import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function raise(item: Item): void {
  const copy = { ...item };
  copy.price = 5;
}

export function raiseWrong(item: Item): void {
  const copy = { ...item };
  copy.price = -5;
}
