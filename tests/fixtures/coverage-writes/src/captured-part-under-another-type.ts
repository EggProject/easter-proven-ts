import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Shelf = { first: { price: PositiveOrZeroNumber } };
type Plain = { price: number };

export function read(): Shelf {
  const shelf: Shelf = { first: { price: 1 } };
  const count = (): number => shelf.first.price;
  count();
  return shelf;
}

export function lowered(): Shelf {
  const shelf: Shelf = { first: { price: 1 } };
  const lower = (): void => {
    const plain: Plain = shelf.first;
    plain.price = -1;
  };
  lower();
  return shelf;
}
