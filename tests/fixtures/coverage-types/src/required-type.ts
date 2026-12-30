import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price?: PositiveOrZeroNumber;
}
export function item(): Required<Item> {
  return { price: 1 };
}

export function itemWrong(): Required<Item> {
  return { price: -1 };
}
