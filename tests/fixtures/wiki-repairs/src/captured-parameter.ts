import type { NonNegative } from "@easter-proven-ts/types";

export function capped(prices: readonly NonNegative[], cap: NonNegative): readonly NonNegative[] {
  const result: NonNegative[] = [];
  for (const price of prices) {
    result.push(Math.min(price, cap));
  }
  return result;
}

export async function cappedLater(price: NonNegative, cap: NonNegative): Promise<NonNegative> {
  const value = await Promise.resolve(price);
  return Math.min(value, cap);
}
