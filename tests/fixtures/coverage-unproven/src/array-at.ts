import type { NonNegative } from "@easter-proven-ts/types";

export function last(prices: readonly NonNegative[]): NonNegative {
  return prices.at(-1) ?? 0;
}
