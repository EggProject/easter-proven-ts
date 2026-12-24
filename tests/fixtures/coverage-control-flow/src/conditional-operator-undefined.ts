import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstOrZero(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const first = prices[0];
  return first === undefined ? 0 : first;
}
export function firstIfFive(prices: readonly number[], index: number): PositiveOrZeroNumber {
  const price = prices[index];
  return price === 5 ? price : 0;
}
export function optionalName(names: readonly NonEmptyString[], isFirst: boolean): string | undefined {
  return isFirst ? names[0] : "none";
}
export function firstNameWrong(names: readonly NonEmptyString[], isFirst: boolean): string {
  return isFirst ? names[0] : "none";
}
export function firstPriceWrong(prices: readonly PositiveOrZeroNumber[], isFirst: boolean): PositiveOrZeroNumber {
  return isFirst ? prices[0] : 0;
}
