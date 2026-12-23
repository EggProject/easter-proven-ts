import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Prices<Keys extends string> = { readonly [Key in Keys]: PositiveOrZeroNumber };

export function teaPrice(prices: Prices<"tea" | "cake">): PositiveOrZeroNumber {
  return prices.tea;
}

export function teaPriceWrong(prices: Prices<"tea" | "cake">): PositiveOrZeroNumber {
  return prices.tea - 1;
}
