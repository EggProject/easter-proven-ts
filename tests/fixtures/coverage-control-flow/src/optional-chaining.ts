import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function priceOrZero(item: Item | undefined): PositiveOrZeroNumber {
  return item?.price ?? 0;
}
