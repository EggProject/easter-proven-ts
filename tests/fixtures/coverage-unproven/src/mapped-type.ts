import type { NonNegative } from "@easter-proven-ts/types";

type Prices<Keys extends string> = { readonly [Key in Keys]: NonNegative };

export function teaPrice(prices: Prices<"tea" | "cake">): NonNegative {
  return prices.tea;
}

export function teaPriceWrong(prices: Prices<"tea" | "cake">): NonNegative {
  return prices.tea - 1;
}
