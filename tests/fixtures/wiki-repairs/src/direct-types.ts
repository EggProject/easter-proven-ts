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
