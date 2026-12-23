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

export function lowest(prices: readonly NonNegative[]): NonNegative {
  return prices.reduce((low: NonNegative, price: NonNegative): NonNegative => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}

export function lowestInOneExpression(prices: readonly NonNegative[]): NonNegative {
  return prices.reduceRight((low: number, price: NonNegative): number => (price < low ? price : low), 5);
}

export function halvesInALoop(prices: readonly NonNegative[]): readonly NonNegative[] {
  const result: NonNegative[] = [];
  for (const price of prices) {
    const half = price / 2;
    result.push(half);
  }
  return result;
}

export function sorted(prices: readonly NonNegative[]): readonly NonNegative[] {
  return [...prices].sort((left: number, right: number): number => {
    const difference = left - right;
    return difference;
  });
}

export function lowestFromTheEnd(prices: readonly NonNegative[]): NonNegative {
  return prices.reduceRight((low: NonNegative, price: NonNegative): NonNegative => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}
