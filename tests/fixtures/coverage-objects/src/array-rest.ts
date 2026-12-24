import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  const [, ...rest] = prices;
  return rest;
}
