import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };

export function priceOf(item: Item): PositiveOrZeroNumber {
  const { price } = item;
  return price;
}
