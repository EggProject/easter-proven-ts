import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: NonNegative };

export function readItem(text: string): Item {
  return JSON.parse(text) as Item;
}
