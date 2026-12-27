import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Stocked {
  stock: PositiveOrZeroNumber;
}
interface Shelf {
  put(item: Stocked): void;
  lowestStock(): PositiveOrZeroNumber;
}
export function lowered(shelf: Shelf): PositiveOrZeroNumber {
  const item: Stocked = { stock: 1 };
  const draft: { stock: number } = item;
  shelf.put(item);
  draft.stock = -1;
  return shelf.lowestStock();
}
