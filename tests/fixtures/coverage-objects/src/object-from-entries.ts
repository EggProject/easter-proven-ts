import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function teaPrice(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const prices: Record<string, number> = Object.fromEntries([["tea", price]]);
  return prices["tea"] ?? 0;
}
