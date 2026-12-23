import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function capped(prices: readonly PositiveOrZeroNumber[], cap: PositiveOrZeroNumber): readonly PositiveOrZeroNumber[] {
  const result: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    result.push(Math.min(price, cap));
  }
  return result;
}

export async function cappedLater(price: PositiveOrZeroNumber, cap: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  const value = await Promise.resolve(price);
  return Math.min(value, cap);
}
