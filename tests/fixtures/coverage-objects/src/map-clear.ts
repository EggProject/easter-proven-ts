import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function cleared(): PositiveOrZeroNumber {
  const prices = new Map<string, number>();
  prices.clear();
  return prices.size;
}
