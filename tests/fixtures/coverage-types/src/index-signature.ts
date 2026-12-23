import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface PriceList {
  readonly [name: string]: PositiveOrZeroNumber;
}

export function teaPrice(prices: PriceList): PositiveOrZeroNumber {
  return prices["tea"] ?? 0;
}
