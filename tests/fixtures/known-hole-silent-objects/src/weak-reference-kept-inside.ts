import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function lowest(): number {
  const reference = new WeakRef<Item>({ price: -1 });
  const found = reference.deref();
  return found === undefined ? 0 : found.price;
}
