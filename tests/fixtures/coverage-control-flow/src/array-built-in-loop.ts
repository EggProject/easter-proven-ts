import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copied(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  const result: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    result.push(price);
  }
  return result;
}
export function copiedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  const result: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    result.push(price - 1);
  }
  return result;
}
