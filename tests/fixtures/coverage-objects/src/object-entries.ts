import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstEntryValue(prices: { readonly tea: PositiveOrZeroNumber; readonly cake: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const entries: [string, number][] = Object.entries(prices);
  return entries.length > 0 ? entries[0]![1] : 0;
}
