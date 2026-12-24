import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
interface Pair {
  first: PositiveOrZeroNumber;
  second: PositiveOrZeroNumber;
}

export function addTo(basket: Basket, price: PositiveOrZeroNumber): void {
  basket.prices.push(price);
}

export function addToOne(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[], price: PositiveOrZeroNumber): void {
  if (isFirst) {
    first.push(price);
  } else {
    second.push(price);
  }
}

export function addWhenPresent(prices: PositiveOrZeroNumber[] | undefined, price: PositiveOrZeroNumber): void {
  if (prices === undefined) {
    throw new RangeError("no prices");
  }
  prices.push(price);
}

export function changeFirst(pair: Pair, price: PositiveOrZeroNumber): void {
  pair.first = price;
}

export function testedPrices(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  const tested: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
    tested.push(price);
  }
  return tested;
}

export function testedWithEvery(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  if (!prices.every((price: number): boolean => Number.isFinite(price) && price >= 0)) {
    throw new RangeError("invalid price");
  }
  return prices.map((price: number): number => price);
}

export function writtenPrice(prices: PositiveOrZeroNumber[], price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  prices[0] = price;
  return price;
}

export function lengthOfSlice(prices: readonly number[]): PositiveOrZeroNumber {
  const count = prices.slice(1).length;
  return count > 0 ? count - 1 : 0;
}
