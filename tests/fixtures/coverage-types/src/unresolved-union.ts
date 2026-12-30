import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priceOrDate(): PositiveOrZeroNumber | Date {
  return -1;
}

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function itemOrDate(): Item | Date {
  return { price: -1 };
}
