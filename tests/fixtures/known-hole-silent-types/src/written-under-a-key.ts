import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Loose = { price: number };

interface ItemsByName extends Record<string, Item> {}

interface ItemsByNumber {
  [name: string]: Loose;
  [position: number]: Item;
}

export function byName(): ItemsByName {
  const items: ItemsByName = {};
  items["tea"] = { price: -1 };
  return items;
}

export function byNumber(): ItemsByNumber {
  const items: ItemsByNumber = {};
  items["1"] = { price: -1 };
  return items;
}
