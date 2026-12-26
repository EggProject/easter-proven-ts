import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Loose = { price: number };

interface Items {
  [name: string]: Item;
}

interface Shop extends Items {}

interface Shelf extends Record<string, Item> {}

interface ItemsByNumber {
  [name: string]: Loose;
  [position: number]: Item;
}

export function inherited(): Shop {
  const shop: Shop = {};
  shop["tea"] = { price: -1 };
  return shop;
}

export function inheritedFromRecord(): Shelf {
  const shelf: Shelf = {};
  shelf["tea"] = { price: -1 };
  return shelf;
}

export function secondSignature(): ItemsByNumber {
  const items: ItemsByNumber = {};
  items["1"] = { price: -1 };
  return items;
}

export function afterADot(): Items {
  const items: Items = {};
  items.tea = { price: -1 };
  return items;
}
