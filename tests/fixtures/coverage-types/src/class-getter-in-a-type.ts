import type { PositiveNumber } from "@easter-proven-ts/types";

export class Shop {
  get price(): PositiveNumber {
    return 1;
  }
}

class Loose {
  get price(): number {
    return -1;
  }
}

export function shop(): Shop {
  return { price: 1 };
}

export function made(): { price: PositiveNumber } {
  return new Shop();
}

export function price(open: Shop): PositiveNumber {
  return open.price;
}

export function shopWrong(): Shop {
  return { price: -1 };
}

export function partialWrong(): Partial<Shop> {
  return { price: -1 };
}

export function priceWrong(): Shop["price"] {
  return -1;
}

export function looseWrong(loose: Loose): Shop {
  return loose;
}
