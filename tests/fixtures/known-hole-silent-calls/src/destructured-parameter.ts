import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf({ price }: { readonly price: PositiveOrZeroNumber }): number {
  return price;
}
