import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstValue(prices: { readonly tea: PositiveOrZeroNumber; readonly cake: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const values: number[] = Object.values(prices);
  return values.length > 0 ? values[0]! : 0;
}
