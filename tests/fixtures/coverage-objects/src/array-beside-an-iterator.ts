import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Shelf {
  price: number;
}
class Emptying {
  public readonly shelf: Shelf = { price: 5 };
  public *[Symbol.iterator](): Generator<number> {
    this.shelf.price = -1;
    yield 1;
  }
}

export function used(emptying: Emptying): number {
  return [...emptying].length;
}
export function last(shelves: readonly Shelf[]): PositiveOrZeroNumber {
  if (!shelves.every((shelf: Shelf): boolean => shelf.price >= 0 && shelf.price < 9)) {
    return 0;
  }
  let found = 0;
  for (const shelf of shelves) {
    found = shelf.price;
  }
  return found;
}
