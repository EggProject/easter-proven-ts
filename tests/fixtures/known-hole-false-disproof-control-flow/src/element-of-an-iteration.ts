import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastByALoop(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last = 0;
  for (const price of prices) {
    last = price;
  }
  const tail = prices[prices.length - 1];
  if (tail === undefined) {
    return 0;
  }
  return last === tail ? 0 : -1;
}

export function sums(): readonly number[] {
  const added: number[] = [];
  let index = 0;
  for (const value of [...[1, 1, 1], -3]) {
    const sum: PositiveOrZeroNumber = value + index;
    added.push(sum);
    index = index + 1;
  }
  return added;
}
