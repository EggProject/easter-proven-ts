import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}
export function item(): Omit<Item, "name"> {
  return { price: 1 };
}

export function itemWrong(): Omit<Item, "name"> {
  return { price: -1 };
}
