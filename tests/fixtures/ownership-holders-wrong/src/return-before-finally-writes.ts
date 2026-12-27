import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
export function made(): Item {
  const item: Item = { price: 1 };
  const plain: Plain = item;
  try {
    return item;
  } finally {
    plain.price = -1;
  }
}
