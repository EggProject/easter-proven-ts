import type { NonNegative } from "@easter-proven-ts/types";

export function afterAThrowingGuard(prices: NonNegative[]): NonNegative {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}

export function afterAPush(): NonNegative {
  const prices: NonNegative[] = [];
  prices.push(4);
  return prices[0];
}
