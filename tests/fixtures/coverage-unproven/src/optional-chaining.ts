import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function priceOrZero(item: Item | undefined): NonNegative {
  return item?.price ?? 0;
}
