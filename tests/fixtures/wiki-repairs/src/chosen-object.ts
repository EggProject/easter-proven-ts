import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };

export function chosenItem(first: Item, takeFirst: boolean): Item {
  if (takeFirst) {
    return first;
  }
  return { price: 1 };
}
