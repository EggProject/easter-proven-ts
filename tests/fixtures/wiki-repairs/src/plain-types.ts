import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
interface NamedItem {
  readonly name: string;
  readonly item: Item;
}
interface Entry {
  readonly item?: Item;
  readonly time?: number;
}
interface ItemBox {
  readonly value: Item;
}

export function namedItems(): readonly NamedItem[] {
  return [{ item: { price: 1 }, name: "tea" }];
}

export function entry(): Entry {
  return { item: { price: 1 } };
}

export function boxedItem(): ItemBox {
  return { value: { price: 1 } };
}

export function priceOfFirst(items: readonly Item[]): PositiveOrZeroNumber {
  const first = items[0];
  if (first === undefined) {
    throw new RangeError("no items");
  }
  return first.price;
}

export function upperName(name: string): string {
  if (name !== name.toUpperCase()) {
    throw new RangeError("invalid name");
  }
  return name;
}

export async function settledItem(): Promise<Item> {
  return { price: 1 };
}

export function yearOf(date: Date): string {
  if (!(date instanceof Date)) {
    throw new RangeError("no date");
  }
  return "date";
}

export function teaItem(): Item {
  return { price: 2 };
}

export function teaPrice(): PositiveOrZeroNumber {
  return teaItem().price;
}

export function priceOfReference(reference: WeakRef<Item>): PositiveOrZeroNumber {
  const found = reference.deref();
  if (found === undefined) {
    throw new RangeError("no item");
  }
  const price = found.price;
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export class Priced {
  readonly price: PositiveOrZeroNumber;
  constructor(price: PositiveOrZeroNumber) {
    this.price = price;
  }
}

export function itemFrom(price: number): Item {
  return { price: Number.isFinite(price) && price >= 0 ? price : 0 };
}

class Tea {
  readonly price: PositiveOrZeroNumber = 1;
}

export function teaClass(): new () => Item {
  return Tea;
}
