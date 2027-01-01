import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byALoop(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  for (const price of prices) {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return prices.map((price: number): number => price);
}

export function byALoopWrong(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  for (const price of prices) {
    if (!Number.isFinite(price) || price < -1) {
      throw new RangeError("invalid price");
    }
  }
  return prices.map((price: number): number => price);
}

// The loop ends at the first element that is 0, so nothing is known about the ones behind it.
export function untilABreakWrong(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  for (const price of prices) {
    if (price === 0) {
      break;
    }
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  }
  return prices.map((price: number): number => price);
}

export function byForEach(prices: readonly number[]): readonly PositiveOrZeroNumber[] {
  prices.forEach((price: number): void => {
    if (!Number.isFinite(price) || price < 0) {
      throw new RangeError("invalid price");
    }
  });
  return prices.map((price: number): number => price);
}
