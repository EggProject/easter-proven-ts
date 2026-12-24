import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fiveOrZero(count: number): PositiveOrZeroNumber {
  return count === 5 ? count : 0;
}

export function amountOrZero(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
    return amount;
  } catch {
    return 0;
  }
}

export function priceOf(item: { price: number }): PositiveOrZeroNumber {
  const price = item.price;
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function halves(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => {
    const half = price / 2;
    return half;
  });
}

export function copied(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.flatMap((price: PositiveOrZeroNumber): PositiveOrZeroNumber[] => [price]);
}

export function lowest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduce((low: PositiveOrZeroNumber, price: PositiveOrZeroNumber): PositiveOrZeroNumber => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}

export function lowestInOneExpression(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduceRight((low: number, price: PositiveOrZeroNumber): number => (price < low ? price : low), 5);
}

export function halvesInALoop(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  const result: PositiveOrZeroNumber[] = [];
  for (const price of prices) {
    const half = price / 2;
    result.push(half);
  }
  return result;
}

export function sorted(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return [...prices].sort((left: number, right: number): number => {
    const difference = left - right;
    return difference;
  });
}

export function lowestFromTheEnd(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduceRight((low: PositiveOrZeroNumber, price: PositiveOrZeroNumber): PositiveOrZeroNumber => {
    const lower = price < low ? price : low;
    return lower;
  }, 5);
}

export function absolute(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  }
  if (value < 0) {
    return -value;
  }
  return value;
}

export function keptOrZero(amount: number): PositiveOrZeroNumber {
  if (Number.isFinite(amount) && amount >= 0) {
    return amount;
  }
  return 0;
}

export function aboveZero(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  if (amount === 0) {
    return 0;
  }
  return amount > 0 ? amount : -1;
}
