import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function last(prices: ReadonlyMap<string, PositiveOrZeroNumber>): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => {
    found = price;
  });
  return found;
}
export function lists(prices: ReadonlyMap<string, PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return [...prices.keys()].length + [...prices.entries()].length + [...prices.values()].length;
}
