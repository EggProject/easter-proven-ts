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
