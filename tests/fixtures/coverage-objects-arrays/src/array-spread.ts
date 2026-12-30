import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function withZero(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return [...prices, 0];
}

export function withZeroWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return [...prices, -1];
}

export function whileTheSecondIsEmpty(first: readonly number[], second: readonly number[]): PositiveOrZeroNumber {
  for (const price of [...first, ...second]) {
    void price;

    if (second.length === 0) {
      return -1;
    }
  }

  return 1;
}

export function whileBothAreEmpty(first: readonly number[], second: readonly number[]): PositiveOrZeroNumber {
  for (const price of [...first, ...second]) {
    void price;

    if (first.length === 0 && second.length === 0) {
      return -1;
    }
  }

  return 1;
}
