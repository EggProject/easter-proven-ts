import type { NonNegative } from "@easter-proven-ts/types";

export function priceOf({ price }: { readonly price: NonNegative }): number {
  return price;
}
