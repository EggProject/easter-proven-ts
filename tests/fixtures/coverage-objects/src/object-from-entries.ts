import type { NonNegative } from "@easter-proven-ts/types";

export function teaPrice(price: NonNegative): NonNegative {
  const prices: Record<string, number> = Object.fromEntries([["tea", price]]);
  return prices["tea"] ?? 0;
}
