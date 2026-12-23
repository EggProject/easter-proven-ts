import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function teaPrice(prices: Readonly<Record<"tea" | "cake", PositiveOrZeroNumber>>): PositiveOrZeroNumber {
  return prices.tea;
}

export function teaPriceWrong(prices: Readonly<Record<"tea" | "cake", PositiveOrZeroNumber>>): PositiveOrZeroNumber {
  return prices.tea - 1;
}
