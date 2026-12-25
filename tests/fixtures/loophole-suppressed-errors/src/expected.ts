import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function read(item: Item, kept: { readonly value: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const before: number = kept.value;
  // @ts-expect-error -- the field is written on purpose
  kept.value = item.price;
  return kept.value - before;
}
