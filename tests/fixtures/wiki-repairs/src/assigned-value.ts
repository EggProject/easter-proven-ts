import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function takenApart(item: Item): PositiveOrZeroNumber {
  let price: number = -1;
  price = item.price;
  return price;
}

export function raised(item: Item): Item {
  const price = item.price + 1;
  if (!Number.isFinite(price)) {
    throw new RangeError("price too large");
  }
  return { price };
}
