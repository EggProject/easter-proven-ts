import type { PositiveNumber } from "@easter-proven-ts/types";

interface Priced {
  price: PositiveNumber;
}

interface Numbered {
  price: number;
}

interface PricedFirst extends Priced, Numbered {}

interface NumberedFirst extends Numbered, Priced {}

interface Merged {
  price: PositiveNumber;
}

interface Merged {
  price: number;
}

export function pricedFirst(): PricedFirst {
  return { price: 1 };
}

export function price(item: PricedFirst, merged: Merged): PositiveNumber {
  return item.price > merged.price ? item.price : merged.price;
}

export function pricedFirstWrong(): PricedFirst {
  return { price: -1 };
}

export function numberedFirstWrong(): NumberedFirst {
  return { price: -1 };
}

export function writtenWrong(item: NumberedFirst): void {
  item.price = -1;
}

export function mergedWrong(): Merged {
  return { price: -1 };
}
