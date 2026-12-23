import type { NonNegative } from "@easter-proven-ts/types";

type Item = { readonly price: NonNegative };

export function chosenItem(first: Item, second: Item, takeFirst: boolean): Item {
  if (takeFirst) {
    return first;
  }
  return second;
}
