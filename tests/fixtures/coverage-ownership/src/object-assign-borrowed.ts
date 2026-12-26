import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function spoil(item: Item): void {
  Object.assign(item, { price: -1 });
}

export function lowered(item: Item): void {
  Object.assign(item, { price: 1 });
}

export function spoilElements(prices: PositiveOrZeroNumber[]): void {
  Object.assign(prices, [-1]);
}

export function spoilFromAPair(item: Item): void {
  const pair: readonly [{ price: number }, { price: number }] = [item, { price: -1 }];
  Object.assign(...pair);
}
