import type { NonNegative } from "@easter-proven-ts/types";

export function firstValue(prices: { readonly tea: NonNegative; readonly cake: NonNegative }): NonNegative {
  const values: number[] = Object.values(prices);
  return values.length > 0 ? values[0]! : 0;
}
