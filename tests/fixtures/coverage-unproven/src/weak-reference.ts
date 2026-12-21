import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function priceOf(reference: WeakRef<Item>): NonNegative {
  return reference.deref()?.price ?? 0;
}
