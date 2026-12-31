import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Prices = readonly PositiveOrZeroNumber[];

export function chosenPrices(first: Prices, takeFirst: boolean): Prices {
  if (takeFirst) {
    return first;
  }
  return [1];
}
