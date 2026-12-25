import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}
export function item(): Pick<Item, "price"> {
  return { price: 1 };
}

export function itemWrong(): Pick<Item, "price"> {
  return { price: -1 };
}
