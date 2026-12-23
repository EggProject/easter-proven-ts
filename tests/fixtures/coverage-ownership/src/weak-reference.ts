import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function priceOf(reference: WeakRef<Item>): PositiveOrZeroNumber {
  return reference.deref()?.price ?? 0;
}
