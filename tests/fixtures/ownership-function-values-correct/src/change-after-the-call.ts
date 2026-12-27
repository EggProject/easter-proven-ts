import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Stocked {
  stock: PositiveOrZeroNumber;
}

interface Shelf {
  put(item: Stocked): void;
  lowestStock(): PositiveOrZeroNumber;
}

export function restocked(shelf: Shelf): PositiveOrZeroNumber {
  const item: Stocked = { stock: 1 };
  shelf.put(item);
  item.stock = 2;
  return shelf.lowestStock();
}

export function lowered(shelf: Shelf): PositiveOrZeroNumber {
  const item: Stocked = { stock: 1 };
  shelf.put(item);
  const draft: { stock: number } = { stock: item.stock };
  draft.stock = -1;
  return shelf.lowestStock();
}
