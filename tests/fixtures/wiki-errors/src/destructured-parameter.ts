import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };

export function priceOf({ price }: Item): PositiveOrZeroNumber {
  return price;
}
