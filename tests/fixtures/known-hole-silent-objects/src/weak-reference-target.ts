import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function referenced(): WeakRef<Item> {
  return new WeakRef<Item>({ price: -1 });
}
