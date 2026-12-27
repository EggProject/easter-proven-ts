import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Plain = { price: number };

export function readByAt(items: Item[]): void {
  const plain: Plain | undefined = items.at(0);
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function readByAtRight(items: Item[]): number {
  const plain: Plain | undefined = items.at(0);
  return plain === undefined ? 0 : plain.price;
}
