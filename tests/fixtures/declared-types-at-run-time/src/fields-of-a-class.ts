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

export class Unasked {
  get price(): number {
    return -1;
  }
}

type Asked = { [Name in keyof Unasked]: PositiveNumber };

export function mappedPrice(asked: Asked): PositiveNumber {
  return asked.price;
}

export function firstPrice(both: Item & Unasked): PositiveNumber {
  return both.price;
}

export function lastPrice(both: Unasked & Item): PositiveNumber {
  return both.price;
}

export class Sale {
  static first: PositiveNumber = 1;
  price: PositiveNumber = 1;
}

export namespace Sale {
  export const second: PositiveNumber = 1;
}

export function firstOf(sale: typeof Sale): PositiveNumber {
  return sale.first;
}
