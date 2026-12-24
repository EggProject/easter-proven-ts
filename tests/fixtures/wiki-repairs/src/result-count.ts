import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function remaining(prices: readonly number[]): PositiveOrZeroNumber {
  const count = prices.values().take(1).toArray().length;
  if (count > 1) {
    throw new RangeError("too many prices");
  }
  return 1 - count;
}

export function currenciesAfterTheFirst(): PositiveOrZeroNumber {
  const count = Intl.supportedValuesOf("currency").length;
  return count > 0 ? count - 1 : 0;
}

export function unitsAfterTheFirstTwo(): PositiveOrZeroNumber {
  const text: string = "\uD83D" + "\uDE00";
  const count = text.length;
  if (count < 2) {
    throw new RangeError("text too short");
  }
  return count - 2;
}
