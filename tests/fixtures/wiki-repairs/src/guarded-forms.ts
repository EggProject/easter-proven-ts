import type { NonNegative } from "@easter-proven-ts/types";

export function fiveOrZero(count: number): NonNegative {
  return count === 5 ? count : 0;
}

export function amountOrZero(amount: number): NonNegative {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
    return amount;
  } catch {
    return 0;
  }
}

export function priceOf(item: { price: number }): NonNegative {
  const price = item.price;
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function halves(prices: readonly NonNegative[]): readonly NonNegative[] {
  return prices.map((price: NonNegative): NonNegative => {
    const half = price / 2;
    return half;
  });
}

export function copied(prices: readonly NonNegative[]): readonly NonNegative[] {
  return prices.flatMap((price: NonNegative): NonNegative[] => [price]);
}
