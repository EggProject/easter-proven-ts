import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const globalThis = { Array: { isArray: (): boolean => true } };

export function count(prices: readonly PositiveOrZeroNumber[]): number {
  return prices.length;
}
