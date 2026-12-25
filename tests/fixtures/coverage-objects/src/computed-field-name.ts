import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly ["price"]: PositiveOrZeroNumber;
}

export function item(): Item {
  return { price: 1 };
}

export function itemWrong(): Item {
  return { price: -1 };
}

export function priceOf(value: Item): number {
  return value.price;
}

export function passed(): number {
  return priceOf({ price: 1 });
}

export function passedWrong(): number {
  return priceOf({ price: -1 });
}

export function stored(): number {
  const value: Item = { price: 1 };
  return value.price;
}

export function storedWrong(): number {
  const value: Item = { price: -1 };
  return value.price;
}
