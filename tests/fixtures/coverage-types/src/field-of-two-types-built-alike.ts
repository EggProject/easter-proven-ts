import type { PositiveNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveNumber;
}

interface Plain {
  price: number;
}

function made(): Item {
  return { price: 1 };
}

function plain(): Plain {
  return { price: -1 };
}

export class Shop {
  items = [made(), plain()];
}

export function price(shop: Shop): number {
  return shop.items[0]!.price;
}

export function priceWrong(shop: Shop): PositiveNumber {
  return shop.items[1]!.price;
}
