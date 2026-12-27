import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function raise(item: Item): void {
  const copy = { ...item };
  const price: typeof copy.price = 5;
  copy.price = price;
}
