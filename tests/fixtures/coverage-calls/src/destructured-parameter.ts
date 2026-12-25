import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOf({ price }: { readonly price: PositiveOrZeroNumber }): number {
  return price;
}

export function priceOrDefault({ price }: { readonly price: PositiveOrZeroNumber } = { price: 1 }): number {
  return price;
}

export function priceOrDefaultWrong({ price }: { readonly price: PositiveOrZeroNumber } = { price: -1 }): number {
  return price;
}

export function priceWithDefault({ price = 1 }: { readonly price?: PositiveOrZeroNumber }): number {
  return price;
}

export function priceWithDefaultWrong({ price = -1 }: { readonly price?: PositiveOrZeroNumber }): number {
  return price;
}
