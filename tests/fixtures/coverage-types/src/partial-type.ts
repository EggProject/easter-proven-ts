import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function item(): Partial<Item> {
  return { price: 1 };
}

export function itemWrong(): Partial<Item> {
  return { price: -1 };
}
