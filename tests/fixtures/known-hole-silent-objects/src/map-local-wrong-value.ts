import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(): ReadonlyMap<string, number> {
  const prices = new Map<string, PositiveOrZeroNumber>();
  prices.set("tea", -1);
  return prices;
}
