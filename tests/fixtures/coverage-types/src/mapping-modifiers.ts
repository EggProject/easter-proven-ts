import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price?: PositiveOrZeroNumber;
}
type Complete<Type> = { -readonly [Key in keyof Type]-?: Type[Key] };
export function item(): Complete<Item> {
  return { price: 1 };
}

export function itemWrong(): Complete<Item> {
  return { price: -1 };
}

type Same<Type> = { [Key in keyof Type]: Type[Key] };

export function sameItem(): Same<Item> {
  return { price: 1 };
}

export function sameItemWrong(): Same<Item> {
  return { price: -1 };
}

export function itemByName(): { readonly [Key in "tea"]: Item } {
  return { tea: { price: 1 } };
}

export function itemByNameWrong(): { readonly [Key in "tea"]: Item } {
  return { tea: { price: -1 } };
}
