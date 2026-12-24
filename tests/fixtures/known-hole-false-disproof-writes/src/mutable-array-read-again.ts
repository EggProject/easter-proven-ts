import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function afterAThrowingGuard(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}

export function afterAPush(): PositiveOrZeroNumber {
  const prices: PositiveOrZeroNumber[] = [];
  prices.push(4);
  return prices[0];
}

export function lengthAfterAPush(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.push(1);
  return prices.length === before + 1 ? 1 : -1;
}

export function lengthAfterAFill(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.fill(1);
  return prices.length === before ? 1 : -1;
}

export function lengthAfterASplice(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.splice(0, 0, 1);
  return prices.length === before + 1 ? 1 : -1;
}

export function lengthAfterAnUnshift(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.unshift(1);
  return prices.length === before + 1 ? 1 : -1;
}

export function elementAfterAFill(prices: number[]): PositiveOrZeroNumber {
  prices.fill(1);
  const price = prices[0];
  return price === undefined ? 0 : price;
}
