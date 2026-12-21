import type { NonNegative } from "@easter-proven-ts/types";

export function teaPrice(prices: Readonly<Record<"tea" | "cake", NonNegative>>): NonNegative {
  return prices.tea;
}

export function teaPriceWrong(prices: Readonly<Record<"tea" | "cake", NonNegative>>): NonNegative {
  return prices.tea - 1;
}
