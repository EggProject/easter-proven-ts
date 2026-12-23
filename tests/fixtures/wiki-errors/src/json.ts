import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };

export function readItem(text: string): Item {
  return JSON.parse(text) as Item;
}
