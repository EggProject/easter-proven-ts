import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
type Named<Type> = { readonly [Key in keyof Type as `item${Capitalize<string & Key>}`]: Type[Key] };
export function item(): Named<Item> {
  return { itemPrice: 1 };
}

export function itemWrong(): Named<Item> {
  return { itemPrice: -1 };
}
