import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstOf(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const first = prices[0];
  if (first === undefined) {
    throw new RangeError("no prices");
  }
  return first;
}

export function pushed(): PositiveOrZeroNumber {
  const prices: PositiveOrZeroNumber[] = [];
  prices.push(4);
  const first = prices[0];
  if (first === undefined) {
    throw new RangeError("no prices");
  }
  return first;
}

export function firstPrice(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  if (price === undefined || !Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function firstName(names: readonly string[]): NonEmptyString {
  const name = names[0];
  if (name === undefined || name.length === 0) {
    throw new RangeError("invalid name");
  }
  return name;
}

export function countAfterReverse(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const count = prices.length;
  prices.reverse();
  return count;
}

export function filled(): PositiveOrZeroNumber {
  const prices: PositiveOrZeroNumber[] = [2, 3];
  prices.fill(1);
  const first = prices[0];
  if (first === undefined) {
    throw new RangeError("no prices");
  }
  return first;
}
