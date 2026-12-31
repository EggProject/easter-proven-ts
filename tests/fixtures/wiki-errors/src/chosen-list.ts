import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Prices = readonly PositiveOrZeroNumber[];

export function chosenPrices(first: Prices, takeFirst: boolean): Prices {
  return takeFirst ? first : [1];
}
