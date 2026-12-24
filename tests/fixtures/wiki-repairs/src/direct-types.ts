import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

interface Items {
  readonly tea: Item;
}

interface Reader {
  readonly read: () => PositiveOrZeroNumber;
}

export function items(): Items {
  return { tea: { price: 1 } };
}

export function priceOf(item: Item): PositiveOrZeroNumber {
  return item.price;
}

export function reader(): Reader {
  return { read: (): PositiveOrZeroNumber => 1 };
}

export function label(name: "tea" | "milk"): string {
  return name === "tea" || name === "milk" ? "known" : "impossible";
}

export function tier(level: 1 | 2): string {
  return level === 1 || level === 2 ? "known" : "impossible";
}

export function itemLabel(name: string): string {
  if (!name.startsWith("item-")) {
    throw new RangeError("invalid name");
  }
  return "item";
}

interface StoreArguments {
  readonly price: PositiveOrZeroNumber;
  readonly fee: PositiveOrZeroNumber;
}

export function storeArguments(): StoreArguments {
  return { fee: 2, price: 1 };
}

export function five(count: bigint): string {
  if (count !== 5n) {
    throw new RangeError("invalid count");
  }
  return "five";
}
