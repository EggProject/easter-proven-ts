import type { NonNegative } from "@easter-proven-ts/types";

interface PriceList {
  readonly [name: string]: NonNegative;
}

export function teaPrice(prices: PriceList): NonNegative {
  return prices["tea"] ?? 0;
}
