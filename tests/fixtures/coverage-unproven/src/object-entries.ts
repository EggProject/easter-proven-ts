import type { NonNegative } from "@easter-proven-ts/types";

export function firstEntryValue(prices: { readonly tea: NonNegative; readonly cake: NonNegative }): NonNegative {
  const entries: [string, number][] = Object.entries(prices);
  return entries.length > 0 ? entries[0]![1] : 0;
}
