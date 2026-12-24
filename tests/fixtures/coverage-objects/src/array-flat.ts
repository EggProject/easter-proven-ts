import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function flattened(prices: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber[] {
  return prices.flat();
}
