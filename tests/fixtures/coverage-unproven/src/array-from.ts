import type { NonNegative } from "@easter-proven-ts/types";

export function copied(prices: readonly NonNegative[]): NonNegative[] {
  return Array.from(prices);
}
