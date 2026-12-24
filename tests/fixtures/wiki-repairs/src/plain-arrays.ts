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

const sold: PositiveOrZeroNumber[] = [];

export function sell(price: number): number {
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  sold.push(price);
  return sold.length;
}

export function fiveAt(prices: readonly number[], index: number): PositiveOrZeroNumber {
  const price = prices[index];
  return price === 5 ? price : 0;
}

export function doubledSecond(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const second = prices[1];
  if (second === undefined) {
    throw new RangeError("no second price");
  }
  const doubled = second * 2;
  if (!Number.isFinite(doubled)) {
    throw new RangeError("price too large");
  }
  return doubled;
}

export function differenceOfEqualPrices(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const first = prices[0];
  const second = prices[1];
  if (first === undefined || second === undefined) {
    return 0;
  }
  return first === second ? first - second : 1;
}

export function firstArgument(...prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices[0];
  return price === undefined ? 0 : price;
}

export class Till {
  readonly prices: PositiveOrZeroNumber[] = [];

  add(price: number): number {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
    this.prices.push(price);
    return this.prices.length;
  }
}

export function halvesWhenPresent(prices: readonly PositiveOrZeroNumber[] | undefined): readonly PositiveOrZeroNumber[] {
  if (prices === undefined) {
    throw new RangeError("no prices");
  }
  const halves: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    halves.push(price / 2);
  }
  return halves;
}

export function pricesOrFive(prices: readonly (PositiveOrZeroNumber | undefined)[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber | undefined): PositiveOrZeroNumber => (price === undefined ? 5 : price));
}
