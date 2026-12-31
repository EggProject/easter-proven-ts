import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function ofSome(item: Item, prices: readonly (number | undefined)[]): void {
  if (prices.length === 0 || prices.some((price: number | undefined = 5): boolean => price === undefined)) {
    return;
  }
  if (prices[0] === undefined) {
    item.price = -1;
  }
}

export function ofEvery(item: Item, prices: readonly (number | undefined)[]): void {
  if (prices.length === 0 || !prices.every((price: number | undefined = 5): boolean => price !== undefined)) {
    return;
  }
  if (prices[0] === undefined) {
    item.price = -1;
  }
}

export function ofFilter(item: Item, prices: readonly (number | undefined)[]): void {
  const kept = prices.filter((price: number | undefined = 5): boolean => price !== undefined);
  if (kept.length > 0 && kept[0] === undefined) {
    item.price = -1;
  }
}

export function ofForEach(item: Item, prices: readonly (PositiveOrZeroNumber | undefined)[]): void {
  prices.forEach((price: number | undefined = -1): void => {
    if (price !== undefined) {
      item.price = price;
    }
  });
}

export function ofMap(item: Item, prices: readonly (PositiveOrZeroNumber | undefined)[]): void {
  const first = prices.map((price: number | undefined = -1): number => (price === undefined ? 0 : price))[0];
  if (first !== undefined) {
    item.price = first;
  }
}

export function ofReduce(item: Item, prices: readonly (PositiveOrZeroNumber | undefined)[]): void {
  item.price = prices.reduce((last: number, price: number | undefined = -1): number => (price === undefined ? last : price), 0);
}

export function mapped(prices: readonly (PositiveOrZeroNumber | undefined)[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber = 5): PositiveOrZeroNumber => price);
}

export function last(prices: readonly (PositiveOrZeroNumber | undefined)[]): PositiveOrZeroNumber {
  let result: number = 0;
  prices.forEach((price: PositiveOrZeroNumber = 5): void => {
    result = price;
  });
  return result;
}

export function added(prices: readonly (PositiveOrZeroNumber | undefined)[]): PositiveOrZeroNumber {
  return prices.reduce((highest: number, price: PositiveOrZeroNumber = 5): number => (price > highest ? price : highest), 0);
}
