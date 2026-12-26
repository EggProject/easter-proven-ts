import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
class Reader {
  public add(item: { readonly price: number }): unknown {
    return item.price;
  }
}
const all: Set<{ price: number }> = new Set<{ price: number }>();
const reader: Reader = all;
export function storedWrong(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  reader.add(item);
  for (const one of all) {
    one.price = -1;
  }
  return item.price;
}
class Cart {
  public total: number = 0;
  public include(item: { readonly price: number }): void {
    this.total += item.price;
  }
}
export function included(cart: Cart): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  cart.include(item);
  return item.price;
}
