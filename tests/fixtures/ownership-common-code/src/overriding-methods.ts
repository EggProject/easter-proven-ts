import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

class Keeping {
  lower(item: Item): void {
    item.price = 1;
  }
  lowerEach(item: Item): void {
    item.price = 1;
  }
  lowerAny(item: Item): void {
    item.price = 1;
  }
}
class Lowering extends Keeping {
  override lower(item: Item): void {
    item.price = 0;
  }
  override lowerEach(...items: Item[]): void {
    for (const item of items) {
      item.price = 0;
    }
  }
  override lowerAny(item: { price: number }): void {
    item.price = -1;
  }
}

export const keepings: readonly Keeping[] = [new Keeping(), new Lowering()];

export function lowered(keeping: Keeping): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  keeping.lower(item);
  return item.price;
}

export function loweredEach(keeping: Keeping): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  keeping.lowerEach(item);
  return item.price;
}

// The closest wrong program: the override takes an item without the condition,
// so it may write a price below zero.
export function loweredAny(keeping: Keeping): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  keeping.lowerAny(item);
  return item.price;
}
