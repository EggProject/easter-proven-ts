import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

export function firstOf(prices: NonNegative[]): NonNegative {
  const first = prices[0];
  if (first === undefined) {
    throw new RangeError("no prices");
  }
  return first;
}

export function pushed(): NonNegative {
  const prices: NonNegative[] = [];
  prices.push(4);
  const first = prices[0];
  if (first === undefined) {
    throw new RangeError("no prices");
  }
  return first;
}

export function firstPrice(prices: readonly number[]): NonNegative {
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
