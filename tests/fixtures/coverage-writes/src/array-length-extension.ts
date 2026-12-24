import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function extended(): number {
  const prices: PositiveOrZeroNumber[] = [1];
  prices.length = 3;
  return prices.length;
}
