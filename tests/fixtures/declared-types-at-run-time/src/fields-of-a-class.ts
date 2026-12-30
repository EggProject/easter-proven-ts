import type { PositiveNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveNumber;
}

function made(): Item {
  return { price: 1 };
}

export class Shop {
  item = made();
}

export class Counted {
  static reads: number = 0;

  get price(): PositiveNumber {
    Counted.reads += 1;

    return 1;
  }
}

export function itemPrice(shop: Shop): PositiveNumber {
  return shop.item.price;
}

export function readsOf(counted: Counted): number {
  return counted === undefined ? -1 : Counted.reads;
}
