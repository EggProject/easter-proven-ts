import type { NonNegative } from "@easter-proven-ts/types";

type Item = { readonly price: NonNegative };

export function chosenItem(first: Item, second: Item, takeFirst: boolean): Item {
  return takeFirst ? first : second;
}
